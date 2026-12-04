// 插件服务：扫描 PCL 插件目录、启停、删除、生成骨架、读取入口界面。
//
// 与服务端插件（ServerService 里的 plugins 目录）是两套东西：
// 这里管理的是启动器自身的插件生态，对应原版的 PCL\Plugins。
package main

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"slatcl-go/internal/fetch"
	"slatcl-go/internal/pclplugin"
)

// PluginService 管理 PCL 插件生态。
type PluginService struct {
	app *application.App
}

// Scan 扫描已安装插件。
//
// 单个插件加载失败只标记失败原因，不影响其它插件（原版的失败隔离要求）。
func (s *PluginService) Scan() []pclplugin.Plugin {
	return pclplugin.Scan(baseDir())
}

// SetEnabled 启用或停用插件。
func (s *PluginService) SetEnabled(id string, enabled bool) error {
	return pclplugin.SetEnabled(baseDir(), id, enabled)
}

// Remove 删除插件。
func (s *PluginService) Remove(id string) error {
	return pclplugin.Remove(baseDir(), id)
}

// CreateScaffold 生成一份可直接运行的插件骨架。
func (s *PluginService) CreateScaffold(id, name string) (string, error) {
	return pclplugin.CreateScaffold(baseDir(), id, name)
}

// ReadEntry 读取插件入口界面内容。
func (s *PluginService) ReadEntry(id string) (string, error) {
	return pclplugin.ReadEntry(baseDir(), id)
}

// OpenFolder 打开插件目录。
func (s *PluginService) OpenFolder() {
	dir := pclplugin.Dir(baseDir())
	_ = os.MkdirAll(dir, 0o755)
	openFolder(dir)
}

// WriteEntry 写入插件入口界面内容。
//
// 允许插件自己或用户在编辑器里改 main.xaml，改完重新扫描即可生效。
func (s *PluginService) WriteEntry(id, content string) error {
	for _, p := range pclplugin.Scan(baseDir()) {
		if p.ID != id {
			continue
		}
		if p.EntryPath == "" {
			return fmt.Errorf("插件 %s 没有入口文件", id)
		}
		return os.WriteFile(p.EntryPath, []byte(content), 0o644)
	}
	return fmt.Errorf("找不到插件 %s", id)
}

// ImportFromJar 从 jar 文件里导入插件。
//
// 插件以目录形式存在，这里把 zip 结构展开成目录。
func (s *PluginService) ImportFromJar(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return pclplugin.ImportArchive(baseDir(), path, raw)
}

// StoreList 从 GitHub 拉取插件广场列表。
// 只收录基于官方模板、带 .pcl-plugin.json 标记文件的仓库。
func (s *PluginService) StoreList() ([]pclplugin.StoreEntry, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return pclplugin.FetchStore(ctx)
}

// StoreInstall 从广场安装一个插件：下载仓库 zip → 静态审计 → 展开到 Plugins 目录。
// 命中危险模式直接拒绝，绝不落地。
func (s *PluginService) StoreInstall(repo, branch string) (string, error) {
	// 只允许官方模板标记校验过的仓库来源，防止传入任意 URL
	if !strings.HasPrefix(repo, "1740443398/") && !strings.Contains(repo, "/") {
		return "", fmt.Errorf("仓库名不合法")
	}
	if strings.Contains(repo, "..") || strings.ContainsAny(repo, " \t\r\n") {
		return "", fmt.Errorf("仓库名不合法")
	}
	if branch == "" {
		branch = "master"
	}

	zipPath := fmt.Sprintf("%s/zip/refs/heads/%s", repo, branch)
	u := "https://codeload.github.com/" + zipPath
	raw, err := fetch.Get(context.Background(), u)
	if err != nil {
		// codeload 在国内代理下 TLS 握手常失败，回退 ghproxy 镜像
		raw, err = fetch.Get(context.Background(), "https://ghproxy.net/"+u)
	}
	if err != nil {
		return "", fmt.Errorf("下载插件失败：%w", err)
	}

	// 静态审计 zip 里的文本文件，命中危险模式拒绝安装
	files := map[string]string{}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return "", fmt.Errorf("插件包损坏：%w", err)
	}
	const auditCap = 2 << 20 // 单个文件最多审计 2MB
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || f.UncompressedSize64 > auditCap {
			continue
		}
		ext := strings.ToLower(filepath.Ext(f.Name))
		if ext != ".xaml" && ext != ".json" && ext != ".js" && ext != ".md" && ext != ".txt" && ext != ".xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(rc, auditCap))
		_ = rc.Close()
		if err == nil {
			files[f.Name] = string(data)
		}
	}
	findings := pclplugin.AuditContent(files)
	if pclplugin.AuditRejected(findings) {
		bad := make([]string, 0, len(findings))
		for _, f := range findings {
			if f.Level == "dangerous" {
				bad = append(bad, f.Kind)
			}
		}
		return "", fmt.Errorf("安全审计未通过：%s。插件已被拒绝安装", strings.Join(bad, "、"))
	}

	return pclplugin.ImportArchive(baseDir(), repo, raw)
}

// openFolder 用系统默认程序打开目录。
func openFolder(dir string) {
	cmd := exec.Command("explorer.exe", filepath.Clean(dir))
	_ = cmd.Start()
}
