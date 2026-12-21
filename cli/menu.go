package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

// choiceMenu 共用向导的输入缓冲区。只有交互终端才能临时切换按键模式。
type choiceMenu struct {
	in       *bufio.Reader
	out      io.Writer
	terminal bool
}

var menuLabels = map[string]string{
	"setup-shared": "共享 infra_docker · 使用项目专属库",
	"setup-docker": "独立 Docker · 启动 MySQL 和 Redis",
	"setup-manual": "手动配置 · 自备 MySQL 和 Redis",
	"setup-deps":   "仅安装依赖",
	"codeup":       "官方固定模板 " + templateVersion, "local": "本地模板目录", "https": "自建 HTTPS 模板",
	"management": "管理系统 · API + 后台", "ai": "AI 应用 · API + 后台 + 助手",
	"site": "企业官网 · 网站", "saas": "SaaS · API + 后台 + 网站 + 会员",
	"app": "移动应用 · API + 后台 + 移动端 + 会员", "tool": "桌面工具", "all": "全部应用与功能", "custom": "自定义 · 保留当前选择",
	"confirm": "确认执行", "edit": "返回修改", "files": "查看文件清单", "cancel": "取消操作",

	"api": "Go 后端", "admin": "管理后台", "web": "网站", "mobile": "移动端", "desktop": "桌面工具",
	"member": "会员（需 API 或用户端）", "agent": "AI 助手（需后台或会员）",
	"weixin": "微信小程序", "android": "Android 应用", "ios": "iOS 应用",
	"mono": "单仓管理全部应用", "separate": "各应用独立建仓", "docker": "生成容器和部署配置",
}

// keyMode 仅在标准终端具备系统 stty 时逐键读取。保存完整终端参数，退出时恢复回显和行输入。
func keyMode() func() error {
	info, err := os.Stderr.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 || os.Getenv("TERM") == "dumb" {
		return nil
	}
	path, err := exec.LookPath("stty")
	if err != nil {
		return nil
	}
	stty := func(args ...string) (string, error) {
		cmd := exec.Command(path, args...)
		cmd.Stdin = os.Stdin
		b, e := cmd.Output()
		return strings.TrimSpace(string(b)), e
	}
	state, err := stty("-g")
	if err != nil || state == "" {
		return nil
	}
	// 过窄时换行会破坏光标定位，改用编号菜单。
	size, _ := stty("size")
	var rows, cols int
	if _, e := fmt.Sscan(size, &rows, &cols); e == nil && (cols > 0 && cols < 64 || rows > 0 && rows < 11) {
		return nil
	}
	restore := func() error { _, e := stty(state); return e }
	// 让 Ctrl+C 作为按键返回，确保取消和正常确认都会经过恢复路径。
	if _, err = stty("-echo", "-icanon", "-isig", "min", "1", "time", "0"); err != nil {
		_ = restore()
		return nil
	}
	return restore
}

// choose 通过明确的候选集合限制输入。单选跟随焦点，多选只在空格或编号键时切换。
func (m choiceMenu) choose(title string, values, defaults []string, multi bool) (result []string, err error) {
	if len(defaults) == 0 && !multi {
		return nil, invalid("缺少默认选项")
	}
	for i, v := range defaults {
		if !slices.Contains(values, v) || slices.Contains(defaults[:i], v) {
			return nil, invalid("未知或重复的选择 " + v)
		}
	}
	if m.terminal {
		if restore := keyMode(); restore != nil {
			defer func() {
				if e := restore(); e != nil {
					err = fmt.Errorf("终端恢复失败，请运行 stty sane：%w", e)
				}
			}()
			return m.navigate(title, values, defaults, multi)
		}
	}
	return m.numbered(title, values, defaults, multi)
}

// draw 将焦点与勾选分开显示，简易菜单传入负数隐藏焦点。
func (m choiceMenu) draw(title string, values, selected []string, pos int) {
	for i, v := range values {
		cursor, mark, label := " ", " ", menuLabels[v]
		if v == "none" {
			label = "不初始化 Git"
			if title == "部署配置" {
				label = "不生成部署文件"
			}
		}
		if pos == i {
			cursor = ">"
		}
		if slices.Contains(selected, v) {
			mark = "x"
		}
		line := fmt.Sprintf("%s %d [%s] %-9s %s", cursor, i+1, mark, v, label)
		if pos == i {
			line = m.color("36", line)
		} else if mark == "x" {
			line = m.color("32", line)
		}
		fmt.Fprintln(m.out, line)
	}

}

// numbered 为不支持逐键输入的终端提供编号，同时兼容原来的名称列表。
func (m choiceMenu) numbered(title string, values, defaults []string, multi bool) ([]string, error) {
	fmt.Fprintln(m.out, title)
	hint := "输入编号或名称，回车接受默认值，q 取消"
	if multi {
		hint = "输入编号或名称，用逗号分隔，回车接受默认值，q 取消"
	}
	fmt.Fprintln(m.out, hint)
	m.draw(title, values, defaults, -1)
	for {
		fmt.Fprint(m.out, "选择 ["+strings.Join(defaults, ",")+"] ")
		line, e := m.in.ReadString('\n')
		if e != nil {
			return nil, invalid("已取消操作")
		}
		line = strings.TrimSpace(line)
		if line == "b" {
			return nil, errBack
		}
		if line == "q" {
			return nil, invalid("已取消操作")
		}
		if line == "" && len(defaults) > 0 {
			return defaults, nil
		}
		selected := strings.Split(strings.ReplaceAll(line, "，", ","), ",")
		valid := multi || len(selected) == 1
		for i, v := range selected {
			v = strings.TrimSpace(v)
			if n, e := strconv.Atoi(v); e == nil && n > 0 && n <= len(values) {
				v = values[n-1]
			}
			selected[i] = v
			valid = valid && slices.Contains(values, v) && !slices.Contains(selected[:i], v)
		}
		if valid {
			return selected, nil
		}
		fmt.Fprintln(m.out, "选择无效，请按上面的编号重新选择。")

	}
}

// navigate 只重绘候选行和提示行。无选择时保留当前焦点，允许继续勾选。
func (m choiceMenu) navigate(title string, values, defaults []string, multi bool) ([]string, error) {
	selected := slices.Clone(defaults)
	pos := 0
	if len(defaults) > 0 {
		pos = slices.Index(values, defaults[0])
	}
	fmt.Fprintln(m.out, title)
	hint := "↑↓ 移动 · 回车确认 · q 取消"
	if multi {
		hint = "↑↓ 移动 · 空格勾选 · 回车确认 · q 取消"
	}
	fmt.Fprintln(m.out, hint)
	notice := ""
	for {
		m.draw(title, values, selected, pos)
		fmt.Fprint(m.out, notice)
		key, e := m.in.ReadByte()
		// 方向键在常规模式和应用模式下分别以 ESC [ 和 ESC O 开头。
		if e == nil && key == 27 {
			key, e = m.in.ReadByte()
			if e == nil && (key == '[' || key == 'O') {
				key, e = m.in.ReadByte()
			}
		}
		if e != nil || key == 3 || key == 4 || key == 'q' {
			fmt.Fprintln(m.out)
			return nil, invalid("已取消操作")
		}
		if key == 'b' {
			fmt.Fprintln(m.out)
			return nil, errBack
		}
		notice = ""
		switch {
		case key == 'A' || key == 'k':
			pos = (pos + len(values) - 1) % len(values)
		case key == 'B' || key == 'j':
			pos = (pos + 1) % len(values)
		case key == ' ' || key >= '1' && int(key-'1') < len(values):
			if key != ' ' {
				pos = int(key - '1')
			}
			if multi {
				v := values[pos]
				if i := slices.Index(selected, v); i >= 0 {
					selected = slices.Delete(selected, i, i+1)
				} else {
					selected = append(selected, v)
				}
			}
		case key == '\n' || key == '\r':
			if len(selected) > 0 {
				fmt.Fprintln(m.out, "\r\033[K已选 "+strings.Join(selected, ", "))
				return selected, nil
			}
			notice = "请至少选择一项"
		}
		// 勾选时立即显示依赖缺项，保留选择，避免擅自增加后台或会员能力。
		if slices.Equal(values, targets) && len(selected) > 0 {
			if err := validateFeatures(config{Targets: selected}); err != nil {
				notice = m.color("33", err.Error())
			}
		}
		if !multi {
			selected = []string{values[pos]}
		}
		fmt.Fprintf(m.out, "\r\033[%dA\033[J", len(values))
	}
}

// color 仅为支持控制序列的终端着色。光标和勾选始终可用纯文本分辨。
func (m choiceMenu) color(code, text string) string {
	if !m.terminal || os.Getenv("TERM") == "dumb" || os.Getenv("NO_COLOR") != "" {
		return text
	}
	if stat, e := os.Stderr.Stat(); e != nil || stat.Mode()&os.ModeCharDevice == 0 {
		return text
	}
	return "\033[" + code + "m" + text + "\033[0m"
}
func (m choiceMenu) warn(e error)          { fmt.Fprintln(m.out, m.color("31", e.Error())) }
func (m choiceMenu) success(label string)  { fmt.Fprintln(m.out, m.color("32", label)) }
func (m choiceMenu) progress(label string) { fmt.Fprintln(m.out, m.color("36", label)) }
func (m choiceMenu) one(title string, values []string, def string) (string, error) {
	picked, err := m.choose(title, values, []string{def}, false)
	if err != nil {
		return def, err
	}
	return picked[0], nil
}
