package handler

import (
	"context"
	"errors"
	"sort"
	"strings"

	pb "ddstarter/api_go/gen/system/v1"
	"ddstarter/api_go/internal/access"
	"ddstarter/api_go/internal/middleware"

	"connectrpc.com/connect"
	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

func bad() error { return connect.NewError(connect.CodeInvalidArgument, errors.New("参数异常")) }
func internalError() error {
	return connect.NewError(connect.CodeInternal, errors.New("服务出错了"))
}
func forbidden() error {
	return connect.NewError(connect.CodePermissionDenied, errors.New("超出可管理范围"))
}

// tree 按权重降序组装菜单，筛选后找不到父级的节点提升到根层。
func tree(items []*pb.Menu) []*pb.Menu {
	sort.SliceStable(items, func(i, j int) bool { return items[i].Sequence > items[j].Sequence })
	byID := map[int64]*pb.Menu{}
	for _, item := range items {
		byID[item.Id] = item
	}
	var roots []*pb.Menu
	for _, item := range items {
		if parent := byID[item.ParentId]; parent != nil {
			parent.Children = append(parent.Children, item)
		} else {
			roots = append(roots, item)
		}
	}
	return roots
}

// canDelegate 仅允许普通操作者转授自己通过有效角色持有的菜单，事务内锁定授权来源。
func canDelegate(ctx context.Context, tx *gorm.DB, menu int64) error {
	if middleware.CtxIsAdmin(ctx) {
		return nil
	}
	uid := middleware.CtxUserId(ctx)
	var held int
	if err := tx.Raw(`SELECT 1 FROM admin_user_role ur JOIN admin_role r ON r.id=ur.role_id AND r.status=1
 JOIN admin_role_menu rm ON rm.role_id=r.id JOIN admin_menu m ON m.id=rm.menu_id AND m.status=1
 WHERE ur.user_id=? AND m.id=? LIMIT 1 FOR SHARE`, uid, menu).Scan(&held).Error; err != nil {
		return internalError()
	}
	if held != 1 {
		return forbidden()
	}
	return nil
}

// guardRole 在写事务核对新旧绑定的可授予范围，避免通过替换关联扩大权限。
func guardRole(ctx context.Context, tx *gorm.DB, id int64, menus []*pb.RoleMenu) error {
	for _, m := range menus {
		if m == nil || m.MenuId <= 0 {
			return bad()
		}
		if e := canDelegate(ctx, tx, m.MenuId); e != nil {
			return e
		}
	}
	if id == 0 || middleware.CtxIsAdmin(ctx) {
		return nil
	}
	var roleID int64
	if e := tx.Raw("SELECT id FROM admin_role WHERE id=? AND status>=0 FOR UPDATE", id).Scan(&roleID).Error; e != nil {
		return internalError()
	}
	if roleID == 0 {
		return bad()
	}
	// 受独立助手授权保护的角色同样属于转授边界，不能只核对菜单集合。
	var assistant int
	if err := tx.Raw("SELECT 1 FROM admin_agent_role WHERE role_id=? FOR SHARE", id).Scan(&assistant).Error; err != nil {
		return internalError()
	}
	if assistant == 1 && !middleware.AllowAgent(ctx, tx, true) {
		return forbidden()
	}
	var existing []int64
	if e := tx.Raw("SELECT menu_id FROM admin_role_menu WHERE role_id=? ORDER BY menu_id FOR SHARE", id).Scan(&existing).Error; e != nil {
		return internalError()
	}
	for _, menu := range existing {
		if e := canDelegate(ctx, tx, menu); e != nil {
			return e
		}
	}
	return nil
}

// guardMenu 核对菜单管理范围及每项资源授权，客户端提供的权限编码不参与判定。
func guardMenu(ctx context.Context, tx *gorm.DB, id int64, resources []*pb.MenuResource) error {
	if id != 0 {
		if err := canDelegate(ctx, tx, id); err != nil {
			return err
		}
	}
	for _, r := range resources {
		if r == nil || r.Method == "" || r.Path == "" {
			return bad()
		}
		key := access.Permission(r.Method, r.Path)
		// 管理端系统路由只能绑定已声明的精确操作，防止未声明的资源获得授权。
		if strings.ContainsAny(r.Path, "*?") || (strings.HasPrefix(r.Path, "/api/v1/") && key == "") {
			return bad()
		}
		if middleware.CtxIsAdmin(ctx) {
			continue
		}
		if key == "" {
			return forbidden()
		}
		ok, err := middleware.Allowed(tx, middleware.CtxUserId(ctx), key, true)
		if err != nil {
			return internalError()
		}
		if !ok {
			return forbidden()
		}
	}
	return nil
}

// 写入冲突的机器码和提示由两个入口共享。每次请求新建错误以隔离响应头。
type writeConflict struct {
	code    string
	message string
	status  connect.Code
}

var (
	roleChanged    = &writeConflict{"ROLE_VERSION_CONFLICT", "角色已变更或失效，请重新加载后再编辑", connect.CodeAborted}
	roleCodeExists = &writeConflict{"ROLE_CODE_EXISTS", "角色编码已存在，请核对角色列表或更换编码", connect.CodeAlreadyExists}
	usernameExists = &writeConflict{"USER_USERNAME_EXISTS", "登录名已被占用，请更换登录名", connect.CodeAlreadyExists}
)

// Error 保留已发布的角色机器码，账号冲突通过元数据另传机器码。
func (c *writeConflict) Error() string {
	if c == roleChanged || c == roleCodeExists {
		return c.code
	}
	return c.message
}

func (c *writeConflict) rpc() *connect.Error {
	e := connect.NewError(c.status, c)
	e.Meta().Set("X-Error-Code", c.code)
	return e
}

// duplicateKey 仅用于自动分配主键且只有一个业务唯一键的账号和角色写入。
// 依赖驱动错误号，避免解析包含用户输入、随语言变化的数据库文本。
func duplicateKey(err error) bool {
	var dbErr *mysql.MySQLError
	return errors.As(err, &dbErr) && dbErr.Number == 1062
}
