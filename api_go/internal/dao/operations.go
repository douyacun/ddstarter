package dao

import (
	"context"
	pb "ddstarter/api_go/gen/system/v1"
	"ddstarter/api_go/internal/cli"
	"gorm.io/gorm"
	"strings"
)

// VisibleUsers 只展示非管理员中角色菜单全部可转授的账号。空角色账号由持有账号权限者管理。
func VisibleUsers(db *gorm.DB, uid int64, admin bool) *gorm.DB {
	if admin {
		return db
	}
	return db.Where("is_admin=0 AND NOT EXISTS (SELECT 1 FROM admin_user_role x JOIN admin_role_menu y ON y.role_id=x.role_id WHERE x.user_id=admin_user.id AND y.menu_id NOT IN ("+heldMenus+"))", uid)
}

const heldMenus = "SELECT rm.menu_id FROM admin_user_role ur JOIN admin_role r ON r.id=ur.role_id AND r.status=1 JOIN admin_role_menu rm ON rm.role_id=r.id JOIN admin_menu m ON m.id=rm.menu_id AND m.status=1 WHERE ur.user_id=?"

// VisibleRoles 只允许读取本人可转授的角色，避免下发越范围菜单。
func VisibleRoles(db *gorm.DB, uid int64, admin bool) *gorm.DB {
	if admin {
		return db
	}
	return db.Where("NOT EXISTS (SELECT 1 FROM admin_role_menu y WHERE y.role_id=admin_role.id AND y.menu_id NOT IN ("+heldMenus+"))", uid)
}

// ManagedAccounts 返回未删除且可管理的账号子查询，复用于会话和日志范围。
func ManagedAccounts(ctx context.Context, uid int64, admin bool) *gorm.DB {
	return VisibleUsers(cli.Session(ctx).Table("admin_user").Where("status>=0"), uid, admin).Select("id")
}

// 账号与角色兼容批量选择，运营列表遵循 Page 的常规上限。
const (
	accountPageLimit   = 10000
	operationPageLimit = 100
)

// pageWindow 将页码转为数据库偏移量。显式 Page 整体优先，缺省才使用旧字段。
func pageWindow(p *pb.Page, number, size, limit int32) (int, int) {
	if p != nil {
		number, size = p.Number, p.Size
	}
	if size < 1 {
		size = 10
	}
	count := int(min(size, limit))
	return (int(max(number, 1)) - 1) * count, count
}

// ReadPage 在同一查询上计数并按稳定主键倒序分页。列名及筛选表达式均由服务端指定。
func ReadPage(db *gorm.DB, p *pb.Page, keyword, columns, search string, dest any) (int64, error) {
	offset, limit := pageWindow(p, 0, 0, operationPageLimit)
	if k := strings.TrimSpace(keyword); k != "" {
		db = db.Where("concat_ws(' ',"+search+") COLLATE utf8mb4_unicode_ci LIKE ?", "%"+k+"%")
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return 0, err
	}
	return total, db.Select(columns).Order("t.id DESC").Offset(offset).Limit(limit).Scan(dest).Error
}
