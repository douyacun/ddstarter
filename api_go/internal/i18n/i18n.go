// Package i18n 管理 API 对外公开的错误提示，不翻译业务数据和日志。
package i18n

import (
	"embed"
	"encoding/json"

	"golang.org/x/text/language"
)

//go:embed locales/*.json
var files embed.FS
var chinese = load("zh-CN")
var english = load("en-US")

func load(lang string) map[Code]string {
	data, err := files.ReadFile("locales/" + lang + ".json")
	if err != nil {
		panic(err)
	}
	var messages map[Code]string
	if err = json.Unmarshal(data, &messages); err != nil {
		panic(err)
	}
	return messages
}

// Error 在未指定语言的内部调用中保持原中文提示。
func (c Code) Error() string {
	if text := chinese[c]; text != "" {
		return text
	}
	return chinese[InternalError]
}

// Text 按请求偏好权重选择支持的语言，不把请求语言写入全局状态。
func (c Code) Text(header string) string {
	tags, _, _ := language.ParseAcceptLanguage(header)
	for _, tag := range tags {
		base, _, _ := tag.Raw()
		switch base.String() {
		case "zh":
			return c.Error()
		case "en":
			if text := english[c]; text != "" {
				return text
			}
			return c.Error()
		}
	}
	return c.Error()
}
