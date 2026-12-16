package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/go-admin-prime/go_admin_prime/internal/dao"
	"github.com/go-admin-prime/go_admin_prime/internal/model"
	"slices"
)

// roleVersion 对角色可编辑字段和全部绑定生成稳定摘要。排序消除查询顺序差异，
// 账号数与授权内容无关，不计入版本。仅序列化整数与字符串，不涉及时间格式或外部输入类型。
func roleVersion(role *model.AdminRole, menus dao.AdminRoleMenuList) string {
	ids := menus.GetMenuIdList()
	slices.Sort(ids)
	data, _ := json.Marshal([]any{role.ID, role.Name, role.Code, role.Description, role.Sequence, role.Status, ids})
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}
