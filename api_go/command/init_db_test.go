package command

import (
	"crypto/rand"
	"errors"
	driver "github.com/go-sql-driver/mysql"
	"os"
	"strings"
	"testing"

	"ddstarter/api_go/internal/model"
	"ddstarter/api_go/internal/utils/sensitive"
	"ddstarter/api_go/scripts"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestInitInput(t *testing.T) {
	for _, pw := range []string{"", "  ", strings.Repeat("a", 73)} {
		if initializeDB(nil, pw) == nil {
			t.Fatal("无效密码应在建表前拒绝")
		}
	}
	if strings.Count(scripts.Schema, "CREATE TABLE ") != 16 || strings.Contains(strings.ToUpper(scripts.Schema), "DROP ") {
		t.Fatal("初始化只允许创建基础表")
	}
}

// TestInitDBMySQL 只允许显式指定专用空库。保留结果供检查，不执行清库。
func TestInitDBMySQL(t *testing.T) {
	// 基线仅验证初始化的系统权限，避免联调环境的可选助手授权混入。
	t.Setenv("DDSTARTER_AGENT_URL", "")
	dsn := os.Getenv("DDSTARTER_INIT_TEST_DSN")
	if dsn == "" {
		t.Skip("需要独立空库 ddstarter_init_test")
	}
	db, err := gorm.Open(mysql.Open(dsn))
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	var name string
	if err := db.Raw("SELECT DATABASE()").Scan(&name).Error; err != nil || name != "ddstarter_init_test" {
		t.Fatal("仅允许专用测试库")
	}
	password := rand.Text()
	if err := initializeDB(db, password); err != nil {
		t.Fatal(err)
	}
	if err := initializeDB(db, password+"x"); err == nil || !strings.Contains(err.Error(), "非空") {
		t.Fatal("重复建库应失败")
	}
	tables, err := db.Migrator().GetTables()
	if err != nil || len(tables) != strings.Count(scripts.Schema, "CREATE TABLE ") {
		t.Fatalf("初始化产生非基线表 %v %v", tables, err)
	}
	var admin model.AdminUser
	if err := db.First(&admin, 1).Error; err != nil || admin.IsAdmin != 1 || !sensitive.IPasswordImpl.Compare(admin.Password, password) {
		t.Fatal("管理员初始化或重复执行保护失败")
	}
	for table, want := range map[string]int64{"member_account": 0, "member_session": 0, "member_file": 0, "member_identity": 0, "admin_agent_role": 0, "admin_agent_confirmation": 0, "admin_user": 1, "admin_user_role": 1, "admin_user_login_log": 0, "admin_role": 1, "admin_menu": 28, "admin_menu_resource": 28, "admin_role_menu": 28, "admin_session": 0, "admin_audit": 0, "admin_option": 2} {
		var got int64
		if err := db.Table(table).Count(&got).Error; err != nil || got != want {
			t.Fatalf("%s 记录数 %d，预期 %d，错误 %v", table, got, want, err)
		}
	}
	// 初始化已经绑定管理员角色，重复写入应由唯一键拒绝。
	var duplicate *driver.MySQLError
	if err := db.Exec("INSERT INTO admin_user_role(user_id,role_id) VALUES (1,1)").Error; !errors.As(err, &duplicate) || duplicate.Number != 1062 {
		t.Fatal("重复角色绑定未被唯一键拒绝", err)
	}
	// 新库的注释直接用于生成模型。第三方适配器自动管理的表不属于业务 DDL。
	var missing int64
	if err := db.Raw(`SELECT COUNT(*) FROM information_schema.columns c JOIN information_schema.tables t
 ON c.table_schema=t.table_schema AND c.table_name=t.table_name
 WHERE c.table_schema=DATABASE() AND LEFT(c.table_name,6)='admin_'
 AND (c.column_comment='' OR t.table_comment='')`).Scan(&missing).Error; err != nil || missing != 0 {
		t.Fatal("基础表或字段缺少注释", missing, err)
	}
	user := model.AdminUser{Username: "ordinary"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	var saved model.AdminUser
	if err := db.First(&saved, user.ID).Error; err != nil || saved.IsAdmin != 0 {
		t.Fatal("普通账号不应自动获得管理员权限")
	}
	if port := os.Getenv("DDSTARTER_TEST_REDIS_PORT"); port != "" {
		t.Run("Login", func(t *testing.T) { checkLogin(t, db, password, port) })
	}
	t.Run("Migration", func(t *testing.T) { t.Chdir(".."); checkMigration(t, db) })
	if port := os.Getenv("DDSTARTER_TEST_REDIS_PORT"); port != "" {
		// 首次回归已经改密。恢复测试账号后在迁移后的同一库上重复整个入口回归。
		if err := db.Model(&admin).UpdateColumn("password", admin.Password).Error; err != nil {
			t.Fatal(err)
		}
		t.Run("LoginAfterMigration", func(t *testing.T) { checkLogin(t, db, password, port) })
	}
}
