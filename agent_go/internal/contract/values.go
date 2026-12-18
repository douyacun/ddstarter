// Package contract 定义引擎通用的请求标识、摘要和错误。
package contract

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"

	"connectrpc.com/connect"
)

// 传输错误复用原有状态码，调用方不能向共享实例写入请求元数据。
var (
	Invalid    = connect.NewError(connect.CodeInvalidArgument, errors.New("请检查请求参数"))
	Denied     = connect.NewError(connect.CodePermissionDenied, errors.New("无权访问该资源"))
	Conflict   = connect.NewError(connect.CodeFailedPrecondition, errors.New("任务状态或数据版本已变化，请刷新"))
	Busy       = connect.NewError(connect.CodeUnavailable, errors.New("助手暂时不可用"))
	KeyPattern = regexp.MustCompile("^[a-zA-Z0-9_-]{1,80}$")
)

// Digest 用于幂等输入比较和不可变文件校验。
func Digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
