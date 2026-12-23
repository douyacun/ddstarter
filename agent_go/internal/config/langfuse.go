package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"
)

// Langfuse 保存 ADK 追踪的导出端点和项目凭据。零值停用导出。
type Langfuse struct {
	TracesURL string
	PublicKey string
	SecretKey string
}

// LoadLangfuse 三项均空时关闭，缺项或地址异常时拒绝启动。
func LoadLangfuse() (Langfuse, error) {
	base := strings.TrimSpace(os.Getenv("LANGFUSE_BASE_URL"))
	public := strings.TrimSpace(os.Getenv("LANGFUSE_PUBLIC_KEY"))
	secret := strings.TrimSpace(os.Getenv("LANGFUSE_SECRET_KEY"))
	if base == "" && public == "" && secret == "" {
		return Langfuse{}, nil
	}
	if base == "" || public == "" || secret == "" {
		return Langfuse{}, fmt.Errorf("启用 Langfuse 需同时设置 LANGFUSE_BASE_URL、LANGFUSE_PUBLIC_KEY 和 LANGFUSE_SECRET_KEY")
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		u.User != nil || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" {
		return Langfuse{}, fmt.Errorf("LANGFUSE_BASE_URL 须为不带认证信息、查询参数或片段的 HTTP(S) 服务根地址")
	}
	if u.Scheme == "http" && u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1" {
		return Langfuse{}, fmt.Errorf("远程 Langfuse 必须使用 HTTPS")
	}
	return Langfuse{TracesURL: u.JoinPath("api/public/otel/v1/traces").String(), PublicKey: public, SecretKey: secret}, nil
}
