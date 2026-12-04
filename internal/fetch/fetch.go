// Package fetch 统一出网：共享连接池、重试、镜像改写、带校验的下载。
package fetch

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// UA 带上启动器标识，Modrinth 等服务会据此放行。
const UA = "SLATCL/1.0 (Go; Minecraft Launcher)"

// Client 是全局连接池。下载是并发的，所以 MaxIdleConnsPerHost 要放大，
// 否则每个新连接都要重新握手，几十个库文件下来握手开销比传输还大。
var Client = &http.Client{
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		MaxIdleConns:          256,
		MaxIdleConnsPerHost:   32,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   12 * time.Second,
		ResponseHeaderTimeout: 40 * time.Second,
		ForceAttemptHTTP2:     true,
	},
}

// ErrNotFound 便于上层区分 404 与网络故障。
var ErrNotFound = errors.New("资源不存在")

func newReq(ctx context.Context, u string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UA)
	req.Header.Set("Accept", "*/*")
	return req, nil
}

// Get 取一段字节，失败重试三次（指数退避）。
func Get(ctx context.Context, u string) ([]byte, error) {
	return GetWithHeaders(ctx, u, nil)
}

// GetWithHeaders 带自定义请求头取字节。
// GitHub API 要求 Accept: application/vnd.github+json，否则未认证请求返回 403。
func GetWithHeaders(ctx context.Context, u string, hdr map[string]string) ([]byte, error) {
	var last error
	for i := 0; i < 3; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(300*i*i) * time.Millisecond):
			}
		}
		req, err := newReq(ctx, u, nil)
		if err != nil {
			return nil, err
		}
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		resp, err := Client.Do(req)
		if err != nil {
			last = err
			continue
		}
		if resp.StatusCode == http.StatusNotFound {
			resp.Body.Close()
			return nil, ErrNotFound
		}
		if resp.StatusCode >= 400 {
			resp.Body.Close()
			last = fmt.Errorf("HTTP %d：%s", resp.StatusCode, u)
			continue
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
		resp.Body.Close()
		if err != nil {
			last = err
			continue
		}
		return data, nil
	}
	return nil, last
}

// GetJSON 取 JSON 并解码。
func GetJSON(ctx context.Context, u string, out any) error {
	raw, err := Get(ctx, u)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("解析 %s 失败：%w", u, err)
	}
	return nil
}

// GetJSONWithHeaders 带自定义请求头取 JSON 并解码。
func GetJSONWithHeaders(ctx context.Context, u string, out any, hdr map[string]string) error {
	raw, err := GetWithHeaders(ctx, u, hdr)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("解析 %s 失败：%w", u, err)
	}
	return nil
}

// PostJSON 发一个 JSON 请求体并解码响应（账号、插件接口用）。
func PostJSON(ctx context.Context, u string, body any, out any, hdr map[string]string) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(string(raw)))
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", UA)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d：%s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(data, out)
}

// Download 下载到 dst，want 非空时校验 SHA1，已存在且校验通过则直接跳过。
// 断点续传用 .part 文件，失败后重跑不会从头来。
func Download(ctx context.Context, src, dst, want string, prog func(done, total int64)) error {
	if want != "" {
		if got, err := Sha1File(dst); err == nil && got == want {
			if prog != nil {
				if st, err := os.Stat(dst); err == nil {
					prog(st.Size(), st.Size())
				}
			}
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}

	part := dst + ".part"
	var start int64
	if st, err := os.Stat(part); err == nil {
		start = st.Size()
	}

	var last error
	for attempt := 0; attempt < 3; attempt++ {
		req, err := newReq(ctx, src, nil)
		if err != nil {
			return err
		}
		if start > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", start))
		}
		resp, err := Client.Do(req)
		if err != nil {
			last = err
			continue
		}
		if resp.StatusCode == http.StatusNotFound {
			resp.Body.Close()
			return ErrNotFound
		}
		if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
			// 本地 .part 比远端还大，丢掉重来
			resp.Body.Close()
			_ = os.Remove(part)
			start = 0
			last = errors.New("续传位置无效")
			continue
		}
		if resp.StatusCode >= 400 {
			resp.Body.Close()
			last = fmt.Errorf("HTTP %d：%s", resp.StatusCode, src)
			continue
		}

		total := resp.ContentLength + start
		flags := os.O_CREATE | os.O_WRONLY
		if start > 0 && resp.StatusCode == http.StatusPartialContent {
			flags |= os.O_APPEND
		} else {
			flags |= os.O_TRUNC
			start = 0
		}
		f, err := os.OpenFile(part, flags, 0o644)
		if err != nil {
			resp.Body.Close()
			return err
		}

		done := start
		buf := make([]byte, 256<<10)
		var werr error
		for {
			n, rerr := resp.Body.Read(buf)
			if n > 0 {
				if _, e := f.Write(buf[:n]); e != nil {
					werr = e
					break
				}
				done += int64(n)
				if prog != nil {
					prog(done, total)
				}
			}
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				werr = rerr
				break
			}
		}
		resp.Body.Close()
		f.Close()
		if werr != nil {
			last = werr
			start = done
			continue
		}
		if want != "" {
			got, err := Sha1File(part)
			if err != nil || got != want {
				_ = os.Remove(part)
				start = 0
				last = fmt.Errorf("校验失败：%s", filepath.Base(dst))
				continue
			}
		}
		if err := os.Remove(dst); err != nil && !os.IsNotExist(err) {
			return err
		}
		return os.Rename(part, dst)
	}
	return last
}

// Sha1File 计算文件 SHA1，读 64KB 一段，避免大文件占内存。
func Sha1File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha1.New()
	if _, err := io.CopyBuffer(h, f, make([]byte, 64<<10)); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Mirror 把 Mojang 官方地址改写到 BMCLAPI 国内镜像。
// 只改主机与已知前缀，路径保持不变，因此 SHA1 仍然对得上。
func Mirror(u string) string {
	if u == "" {
		return u
	}
	repl := []struct{ from, to string }{
		{"https://piston-meta.mojang.com", "https://bmclapi2.bangbang93.com"},
		{"https://launchermeta.mojang.com", "https://bmclapi2.bangbang93.com"},
		{"https://launcher.mojang.com", "https://bmclapi2.bangbang93.com"},
		{"https://piston-data.mojang.com", "https://bmclapi2.bangbang93.com"},
		{"https://resources.download.minecraft.net", "https://bmclapi2.bangbang93.com/assets"},
		{"https://libraries.minecraft.net", "https://bmclapi2.bangbang93.com/maven"},
		{"https://maven.minecraftforge.net", "https://bmclapi2.bangbang93.com/maven"},
		{"https://files.minecraftforge.net/maven", "https://bmclapi2.bangbang93.com/maven"},
		// 社区资源镜像，规则对齐 PCL2 的 DlSourceModGet：
		// Modrinth 与 CurseForge 的接口、CDN 都走 mcimirror。
		{"https://api.modrinth.com", "https://mod.mcimirror.top/modrinth"},
		{"https://staging-api.modrinth.com", "https://mod.mcimirror.top/modrinth"},
		{"https://cdn.modrinth.com", "https://mod.mcimirror.top"},
		{"https://api.curseforge.com", "https://mod.mcimirror.top/curseforge"},
		{"https://edge.forgecdn.net", "https://mod.mcimirror.top"},
		{"https://mediafilez.forgecdn.net", "https://mod.mcimirror.top"},
		{"https://media.forgecdn.net", "https://mod.mcimirror.top"},
	}
	out := u
	for _, r := range repl {
		if strings.HasPrefix(out, r.from) {
			out = r.to + strings.TrimPrefix(out, r.from)
		}
	}
	return out
}

// DownloadMirror 下载文件，优先走镜像地址，失败再回退原始地址。
//
// 社区资源（Modrinth / CurseForge）的 CDN 在国内很慢，
// PCL2 用 mod.mcimirror.top 做中转，这里沿用同一套规则。
// 镜像缺文件或超时时会自动回退，不会因为镜像挂了就没法装资源。
func DownloadMirror(ctx context.Context, u, dst, sha1 string, progress func(done, total int64)) error {
	mirrored := Mirror(u)
	if mirrored == u {
		return Download(ctx, u, dst, sha1, progress)
	}
	if err := Download(ctx, mirrored, dst, sha1, progress); err == nil {
		return nil
	}
	// 镜像失败（多半是文件没同步），用原始地址再试一次
	return Download(ctx, u, dst, sha1, progress)
}
