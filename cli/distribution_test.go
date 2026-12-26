package main

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCodeupSnapshot 逆序构建模拟 Git 归档，证明输出只取清单内容且与本地打包顺序一致。
func TestCodeupSnapshot(t *testing.T) {
	src := testRoot(t)
	var raw bytes.Buffer
	w := tar.NewWriter(&raw)
	paths := strings.Fields(manifest)
	for i := len(paths) - 1; i >= 0; i-- {
		b, err := read(src, paths[i])
		must(t, err)
		must(t, w.WriteHeader(&tar.Header{Name: paths[i], Size: int64(len(b)), Mode: 0644}))
		_, err = w.Write(b)
		must(t, err)
	}
	must(t, w.WriteHeader(&tar.Header{Name: "cli/main.go", Mode: 0644}))
	must(t, w.Close())
	zip, err := templateFromTar(raw.Bytes(), manifest, templateVersion)
	must(t, err)
	must(t, pack(options{source: src, output: "local.zip"}, &result{}))
	local, err := os.ReadFile("local.zip")
	must(t, err)
	if !bytes.Equal(zip, local) {
		t.Fatal("归档与本地 ZIP 不同")
	}
	if _, err = templateFromTar(raw.Bytes()[:512], manifest, templateVersion); err == nil {
		t.Fatal("接受了截断归档")
	}
	for _, kind := range []byte{tar.TypeSymlink, tar.TypeReg} {
		raw.Reset()
		w = tar.NewWriter(&raw)
		for _, k := range []byte{kind, tar.TypeReg} {
			must(t, w.WriteHeader(&tar.Header{Name: paths[0], Typeflag: k, Mode: 0644}))
		}
		must(t, w.Close())
		if _, err = templateFromTar(raw.Bytes(), manifest, templateVersion); err == nil || !strings.Contains(err.Error(), "条目无效") {
			t.Fatalf("未拒绝重复路径或链接 %v", err)
		}
	}
}

// TestDistributionPins 验证版本或摘要冲突在联网前被拒绝。离线缓存损坏不得尝试重新下载。
func TestDistributionPins(t *testing.T) {
	testRoot(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", t.TempDir())
	c := config{}
	c.Template.Version = "local"
	if defaultSource(options{}, c) != officialSource {
		t.Fatal("工作区外应默认使用固定发布源")
	}
	must(t, os.WriteFile("cli", nil, 0600))
	if defaultSource(options{}, c) != officialSource {
		t.Fatal("同名普通文件触发本地模板")
	}
	must(t, os.Remove("cli"))
	must(t, os.Mkdir("cli", 0700))
	must(t, os.WriteFile("cli/files.txt", nil, 0600))
	if defaultSource(options{}, c) != "." || defaultSource(options{release: templateVersion}, c) != officialSource {
		t.Fatal("本地来源选择错误")
	}
	for _, o := range []options{{release: "0.0.1"}, {release: previousVersion, sha: officialSHA}, {release: templateVersion, sha: previousSHA}, {release: legacyVersion, sha: officialSHA}, {release: templateVersion, sha: legacySHA}, {sha: strings.Repeat("0", 64)}} {
		_, err := resolve(&o, &c)
		expectCode(t, err, 2)
	}
	cache := filepath.Join(home, ".ddstarter/cache/templates", officialSHA+".zip")
	must(t, os.MkdirAll(filepath.Dir(cache), 0700))
	for _, corrupt := range []bool{false, true} {
		if corrupt {
			must(t, os.WriteFile(cache, []byte("bad"), 0600))
		}
		o := options{release: templateVersion, offline: true}
		_, err := resolve(&o, &c)
		expectCode(t, err, 2)
		if !strings.Contains(err.Error(), "离线") {
			t.Fatal(err)
		}
	}
}

// TestTemplateInputs 用发行包和本地源码交替生成时，固定摘要只能选择对应的清单和说明。
func TestTemplateInputs(t *testing.T) {
	for _, sha := range []string{"", legacySHA, previousSHA, layeredSHA, configOnlySHA, hertzSHA, rpcSHA, startSHA, chatSHA, sharedProtoSHA, officialSHA, strings.Repeat("a", 64), officialSHA} {
		list, guide := templateInputs(sha)
		if sha == legacySHA {
			if list != legacyManifest || guide != legacyGuide {
				t.Fatal("旧版模板未使用原始快照")
			}
		} else if sha == officialSHA {
			if list != currentManifest || guide != currentGuide {
				t.Fatal("当前发行快照不匹配")
			}
		} else if sha == sharedProtoSHA {
			if list != sharedProtoManifest || guide != sharedProtoGuide {
				t.Fatal("2.3.0 快照不匹配")
			}
		} else if sha == chatSHA {
			if list != chatManifest || guide != chatGuide {
				t.Fatal("2.2.0 快照不匹配")
			}
		} else if sha == startSHA {
			if list != startManifest || guide != startSnapshotGuide {
				t.Fatal("2.1.0 快照不匹配")
			}
		} else if sha == rpcSHA {
			if list != rpcManifest || guide != rpcGuide {
				t.Fatal("2.0.0 快照不匹配")
			}
		} else if sha == hertzSHA {
			if list != hertzManifest || guide != hertzGuide {
				t.Fatal("1.5.1 快照不匹配")
			}
		} else if sha == configOnlySHA {
			if list != configOnlyManifest || guide != configOnlyGuide {
				t.Fatal("1.5.0 快照不匹配")
			}
		} else if sha == layeredSHA {
			if list != layeredManifest || guide != layeredGuide {
				t.Fatal("1.4.2 快照不匹配")
			}
		} else if sha == previousSHA {
			if list != publishedManifest || guide != publishedGuide {
				t.Fatal("发行快照与已发布项目摘要不一致")
			}
		} else if list != manifest || guide != startGuide {
			t.Fatal("本地清单混入旧版文件")
		}
	}
}

// TestGitHubRelease 核对发行快照和旧项目升级方向。
func TestGitHubRelease(t *testing.T) {
	if version != templateVersion || officialSource != "github://ddstarter" || olderCLI(version, "2.4.0-dev") || !olderCLI("2.4.0", version) {
		t.Fatal("GitHub 版本切换错误")
	}
	list, guide := templateInputs(releaseHashes["2.4.0"])
	if list != codeupLastManifest || guide != codeupLastGuide || list == currentManifest {
		t.Fatal("旧版快照不匹配")
	}
}
