package dao

import (
	"ddstarter/api_go/internal/model"
	"gorm.io/gorm"
)

// FreezeDecision 同一任务只保留第一份冻结请求，重试只能取得本人同摘要的原确认编号及期限。
func FreezeDecision(db *gorm.DB, x *model.AdminAgentConfirmation) error {
	if e := db.Exec("INSERT INTO admin_agent_confirmation(run_id,actor,approval,digest,payload,expires) VALUES(?,?,?,?,?,?) ON DUPLICATE KEY UPDATE run_id=run_id", x.RunID, x.Actor, x.Approval, x.Digest, x.Payload, x.Expires).Error; e != nil {
		return e
	}
	return db.Raw("SELECT approval,expires FROM admin_agent_confirmation WHERE run_id=? AND actor=? AND digest=? AND committed=0", x.RunID, x.Actor, x.Digest).Row().Scan(&x.Approval, &x.Expires)
}

// ReadDecision 按本人和完整引用读取。提交时加锁等待前一次决议完成。
func ReadDecision(tx *gorm.DB, x *model.AdminAgentConfirmation, lock bool) error {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	return tx.Raw("SELECT committed,expires,payload FROM admin_agent_confirmation WHERE run_id=? AND actor=? AND approval=? AND digest=?"+suffix, x.RunID, x.Actor, x.Approval, x.Digest).Row().Scan(&x.Committed, &x.Expires, &x.Payload)
}

// MarkDecision 修改已锁定的回执。调用方在同一事务内更新业务数据并提交。
func MarkDecision(tx *gorm.DB, run string) error {
	return tx.Exec("UPDATE admin_agent_confirmation SET committed=1 WHERE run_id=?", run).Error
}
