package config

import (
	"path/filepath"
	"testing"
)

// TestProjectConfiguration 走真实加载器验证当前检出的助手和 Skill，覆盖生成项目的入口裁剪。
func TestProjectConfiguration(t *testing.T) {
	var cfg Config
	if err := cfg.Load(filepath.Join("..", "..", "config", "config.yaml")); err != nil {
		t.Fatalf("G05 项目配置无法加载，请核对入口、受众、工具和技能引用：%v", err)
	}
	if len(cfg.Assistants) == 0 || cfg.Revision == "" {
		t.Fatal("G05 缺少有效助手或配置版本")
	}
}
