package main

import (
	"bytes"
	_ "embed"
	"strings"
	"text/template"
)

//go:embed workflow.md.tmpl
var workflowText string

// projectGuide 仅裁剪不适用的仓库章节，沿用原有编码约束。项目指引由 CLI 渲染，
// 不改动已发布的模板归档，也不把模板仓私有维护命令带进业务项目。
func projectGuide(source []byte, c config) ([]byte, error) {
	common, _, ok := strings.Cut(string(source), "\n## 模板仓库专用\n")
	if !ok || !strings.HasPrefix(common, "# DDStarter 开发约定\n") {
		return nil, invalid("开发指南缺少模板边界或标题")
	}
	api, admin := has(c, "api"), has(c, "admin")
	member := has(c, "member")
	proto := api || admin || member && (has(c, "web") || has(c, "mobile"))
	var kept []string
	for _, section := range strings.Split(common, "\n## ") {
		title, _, _ := strings.Cut(section, "\n")
		switch title {
		case "管理端验证":
			if !admin {
				continue
			}
		case "数据库设计与迁移", "按改动范围验证":
			if !api {
				continue
			}
		case "Agent 与工具（涉及 agent_go 时适用）":
			if !has(c, "agent") || !api {
				continue
			}
		}
		// 纯客户端保留通用的错误、契约和注释约定，移除仅在 API 仓库生效的文件操作。
		if !api {
			var lines []string
			for _, line := range strings.Split(section, "\n") {
				if strings.Contains(line, "api_go/") || strings.HasPrefix(line, "- API 的 main.go") || !proto && strings.Contains(line, "`proto/`") {
					continue
				}
				lines = append(lines, line)
			}
			section = strings.Join(lines, "\n")
		}
		// 独立仓库与无 Git 项目不能沿用模板的单仓分支操作说明。
		if title == "仓库与职责边界" && c.Git != "mono" {
			lines := strings.Split(section, "\n")
			for i, line := range lines {
				if strings.HasPrefix(line, "- 在一个仓库中") {
					lines[i] = "- 构建和测试在所属模块执行。"
					if c.Git == "separate" {
						lines[i] += "各模块独立维护 Git 历史，跨端改动逐仓核对契约版本和发布顺序。"
					}
				}
			}
			section = strings.Join(lines, "\n")
		}
		kept = append(kept, section)
	}
	var apps []string
	for _, t := range c.Targets {
		if directories[t] != "" {
			apps = append(apps, t)
		}
	}
	if len(apps) == 0 {
		return nil, invalid("缺少可验证应用")
	}
	tmpl, err := template.New("workflow").Option("missingkey=error").Parse(workflowText)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.WriteString(strings.Replace(strings.TrimSpace(strings.Join(kept, "\n## ")), "# DDStarter 开发约定", "# "+c.Project.ID+" 开发约定", 1) + "\n\n")
	err = tmpl.Execute(&out, map[string]any{
		"API": api, "Admin": admin, "Member": member, "Proto": proto, "AgentConfig": api && has(c, "agent"),
		"Web": has(c, "web"), "Mobile": has(c, "mobile"), "Desktop": has(c, "desktop"),
		"Platforms": strings.Join(c.Platforms, "、"), "Targets": strings.Join(c.Targets, "、"), "Example": apps[0],
	})
	return out.Bytes(), err
}
