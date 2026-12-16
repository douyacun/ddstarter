// Package delegation 实现 API 和独立引擎之间的短期、单用途委托。
package delegation

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"
)

// Body 以确定性编码绑定调用内容，避免协议重新编码改变签名。
func Body(m any) []byte {
	b, err := (proto.MarshalOptions{Deterministic: true}).Marshal(m.(proto.Message))
	if err != nil {
		return nil
	}
	return b
}

// signature 同时绑定项目、入口和任务，模型工具无法复用签名调用决议入口。
func signature(h http.Header, method string, b []byte) string {
	mac := hmac.New(sha256.New, []byte(os.Getenv("DDSTARTER_AGENT_KEY")))
	fmt.Fprintf(mac, "%q %q %q %q %q %x", os.Getenv("DDSTARTER_AGENT_PROJECT"), method, h.Get("X-Actor"), h.Get("X-Run"), h.Get("X-Deadline"), sha256.Sum256(b))
	return hex.EncodeToString(mac.Sum(nil))
}

// Sign 仅用于服务间新建的请求，不透传浏览器凭据。
func Sign(h http.Header, method, actor, run string, b []byte) {
	h.Set("X-Actor", actor)
	h.Set("X-Run", run)
	h.Set("X-Deadline", strconv.FormatInt(time.Now().Unix()+45, 10))
	h.Set("X-Delegation", signature(h, method, b))
}

// Verify 在已配置且剩余有效期合理时返回受托用户，失败统一返回零。
func Verify(h http.Header, method string, b []byte) int64 {
	id, member := VerifyActor(h, method, b)
	if member {
		return 0
	}
	return id
}

// VerifyActor 先核对完整签名再拆分主体。保持旧版后台数字身份的签名格式。
func VerifyActor(h http.Header, method string, b []byte) (int64, bool) {
	deadline, _ := strconv.ParseInt(h.Get("X-Deadline"), 10, 64)
	now := time.Now().Unix()
	if len(os.Getenv("DDSTARTER_AGENT_KEY")) < 32 || os.Getenv("DDSTARTER_AGENT_PROJECT") == "" || deadline < now || deadline > now+60 || !hmac.Equal([]byte(signature(h, method, b)), []byte(h.Get("X-Delegation"))) {
		return 0, false
	}
	raw, member := strings.CutPrefix(h.Get("X-Actor"), "member-")
	id, e := strconv.ParseInt(raw, 10, 64)
	if e != nil || id < 1 {
		return 0, false
	}
	return id, member
}
