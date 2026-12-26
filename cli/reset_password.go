package main

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// resetPassword 使用项目原有的数据库驱动与密码实现，不把口令交给命令参数或 JSON。
func resetPassword(c config, o options, r *result) error {
	if !has(c, "api") || externalConnections() || os.Getenv("DDSTARTER_ENV") != "" {
		return invalid("仅支持无外部连接覆盖的本地 API 项目")
	}
	cfg, err := read(".", localAPI)
	if err != nil {
		return invalid("请先运行 ddstarter setup 配置本地 API")
	}
	db := c.Project.ID
	if bytes.HasPrefix(cfg, []byte(sharedMarker)) {
		db = sharedName(c)
	}
	if data, e := read(".", adminFile); e == nil {
		if !bytes.HasPrefix(data, []byte("DDSTARTER_ADMIN_PASSWORD=")) || bytes.Contains(bytes.TrimSuffix(data, []byte("\n")), []byte("\n")) {
			return conflict("请先备份非标准 .env.admin 文件")
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	plan := "重置本地库 " + db + " 的 admin 密码，撤销该账号全部会话并更新 .env.admin"
	if o.dry {
		r.Status = "preview"
		r.Message = plan
		return nil
	}
	if !o.yes {
		if !o.interactive() {
			return invalid("请在终端确认或传 --yes")
		}
		if err := confirmSetup([]string{plan}); err != nil {
			return err
		}
	}
	dir, err := os.MkdirTemp("api_go", ".ddstarter-reset-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	mod := c.Project.Module + "/api_go"
	source := fmt.Sprintf(resetProgram, mod+"/config", mod+"/internal/cli", mod+"/internal/utils/sensitive")
	if err = os.WriteFile(filepath.Join(dir, "main.go"), []byte(source), 0600); err != nil {
		return err
	}
	password := rand.Text()
	const pending = adminFile + ".pending"
	if err = privateFile(pending, []byte("DDSTARTER_ADMIN_PASSWORD="+password+"\n")); err != nil {
		return conflict("无法暂存新密码，请检查 .env.admin.pending 和目录权限")
	}
	cmd := exec.Command("go", "run", "-mod=readonly", filepath.Base(dir)+"/main.go", db)
	cmd.Dir = "api_go"
	cmd.Env = localProcessEnv()
	cmd.Stdin = strings.NewReader(password)
	if err = cmd.Run(); err != nil {
		os.Remove(pending)
		return invalid("重置失败，请核对 Go 依赖、开发库连接、表结构及初始管理员状态")
	}
	if err = os.Rename(pending, adminFile); err != nil {
		return conflict("重置已生效，新密码保存在 .env.admin.pending，请核对文件权限")
	}
	r.initialPassword = password
	r.Message = "admin 密码已重置，旧会话已撤销，新密码见 .env.admin"
	return nil
}

// 复用已有生成项目的 Go 模块，避免要求旧项目先升级 API。锁定原始账号并在提交前校验新摘要。
const resetProgram = `package main
import (
 "crypto/rand"
 "io"
 "os"
 %q
 %q
 %q
 "gorm.io/gorm"
 "gorm.io/gorm/logger"
)
func main(){
 if config.LoadConfig("config/config.yml")!=nil {os.Exit(1)}
 m:=config.App.CfMysql
 if (config.App.Env!="debug" && config.App.Env!="test") || m.Host!="127.0.0.1" || m.DbName!=os.Args[1] {os.Exit(1)}
 db,e:=cli.NewDbClient(m)
 if e!=nil{os.Exit(1)}
 pass,e:=io.ReadAll(os.Stdin)
 if e!=nil || len(pass)<20 {os.Exit(1)}
 hash,e:=sensitive.IPasswordImpl.Encrypt(string(pass))
 if e!=nil{os.Exit(1)}
 e=db.Session(&gorm.Session{Logger:logger.Discard}).Transaction(func(tx *gorm.DB)error{
 var id int64
 if e:=tx.Raw("SELECT id FROM admin_user WHERE id=1 AND BINARY username='admin' AND status=1 AND is_admin=1 FOR UPDATE").Row().Scan(&id);e!=nil{return e}
 if e:=tx.Exec("UPDATE admin_user SET password=? WHERE id=?",hash,id).Error;e!=nil{return e}
 var saved string
 if e:=tx.Raw("SELECT password FROM admin_user WHERE id=?",id).Row().Scan(&saved);e!=nil{return e}
 if !sensitive.IPasswordImpl.Compare(saved,string(pass)){return gorm.ErrInvalidData}
 if e:=tx.Exec("DELETE FROM admin_session WHERE user_id=?",id).Error;e!=nil{return e}
 return tx.Exec("INSERT INTO admin_audit(actor,target,operation,result,trace,request_id,ip) VALUES(0,?,'ddstarter.reset-password','ok',?,'','127.0.0.1')",id,rand.Text()).Error
 })
 if e!=nil {os.Exit(1)}
}
`
