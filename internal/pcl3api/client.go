// Package pcl3api 接入 SLATCL 自有服务端（Byethost 免费主机）。
//
// 这个主机对每个访客先返回一页 JS 挑战：
//
//	var a=toNumbers("key"), b=toNumbers("iv"), c=toNumbers("cipher");
//	document.cookie = "__test=" + toHex(slowAES.decrypt(c, 2, a, b));
//
// 也就是标准 AES-128-CBC、无填充解密。算出 __test 后带上就能正常访问接口。
// cookie 有效期 6 小时，这里按 4 小时缓存复用，避免每次请求都多走一轮。
package pcl3api

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// BaseURL 是服务端根地址。
const BaseURL = "https://slatcl.byethost8.com"

// ClientAPIKey 是服务端区分「PCL3 客户端」与浏览器的共享密钥。
//
// 这属于敏感信息，不随源码分发。取值按以下优先级：
//
//  1. 环境变量 SLATCL_CLIENT_KEY（部署环境注入）
//  2. 构建期 ldflags -X 注入（build.sh 从 secrets/client_key.txt 读取）
//  3. 本地 secrets/client_key.txt（开发自用，目录已加入 .gitignore）
//
// 三者都没有时为空，服务端会拒绝社区接口的写操作，但其余功能不受影响。
var ClientAPIKey = ""

// clientKey 返回本次请求实际使用的客户端密钥，按优先级依次回退。
func clientKey() string {
	if k := strings.TrimSpace(os.Getenv(envClientKey)); k != "" {
		return k
	}
	if k := strings.TrimSpace(ClientAPIKey); k != "" {
		return k
	}
	if k := readKeyFile(); k != "" {
		return k
	}
	return ""
}

// envClientKey 是环境变量名，公开以便部署方查阅。
const envClientKey = "SLATCL_CLIENT_KEY"

// keyFileRel 是本地密钥文件的相对路径（相对程序工作目录）。
const keyFileRel = "secrets/client_key.txt"

// readKeyFile 读取本地密钥文件；不存在或格式不对时返回空串。
func readKeyFile() string {
	raw, err := os.ReadFile(keyFileRel)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

const cookieLifetime = 4 * time.Hour

var hexNums = regexp.MustCompile(`toNumbers\("([0-9a-fA-F]{32,})"\)`)

// Client 是与服务端的对话器，内部缓存挑战 cookie。
type Client struct {
	HTTP *http.Client

	mu       sync.Mutex
	cookie   string
	cookieAt time.Time
}

// New 构造客户端。
func New() *Client {
	return &Client{HTTP: &http.Client{Timeout: 15 * time.Second}}
}

// solveChallenge 从挑战页算出 __test cookie。
func solveChallenge(page string) string {
	m := hexNums.FindAllStringSubmatch(page, 3)
	if len(m) < 3 {
		return ""
	}
	key, err1 := hex.DecodeString(m[0][1])
	iv, err2 := hex.DecodeString(m[1][1])
	data, err3 := hex.DecodeString(m[2][1])
	if err1 != nil || err2 != nil || err3 != nil || len(key) != 16 || len(iv) != 16 || len(data)%16 != 0 {
		return ""
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return ""
	}
	out := make([]byte, len(data))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, data)
	return hex.EncodeToString(out)
}

func isChallenge(page string) bool {
	return strings.Contains(page, "slowAES.decrypt") ||
		(strings.Contains(page, "aes.js") && strings.Contains(page, "__test"))
}

// endpoint 拼出接口地址，action 会被 URL 编码需求由调用方保证是简单标识符。
func endpoint(action string, params map[string]string) string {
	u := BaseURL + "/api/index.php?action=" + action
	for k, v := range params {
		u += "&" + k + "=" + v
	}
	return u
}

func (c *Client) do(ctx context.Context, url string, cookie string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-PCL3-Key", clientKey())
	req.Header.Set("User-Agent", "SLATCL-Go/1.0")
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: "__test", Value: cookie})
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}

// Get 取接口原始文本，自动处理 JS 挑战并重试一次。
func (c *Client) Get(ctx context.Context, action string, params map[string]string) ([]byte, error) {
	c.mu.Lock()
	cached := c.cookie
	if c.cookie != "" && time.Since(c.cookieAt) > cookieLifetime {
		cached = ""
		c.cookie = ""
	}
	c.mu.Unlock()

	url := endpoint(action, params)
	raw, err := c.do(ctx, url, cached)
	if err != nil {
		return nil, err
	}
	if !isChallenge(string(raw)) {
		return raw, nil
	}

	solved := solveChallenge(string(raw))
	if solved == "" {
		return nil, errors.New("服务端挑战解析失败")
	}
	c.mu.Lock()
	c.cookie = solved
	c.cookieAt = time.Now()
	c.mu.Unlock()

	raw, err = c.do(ctx, url, solved)
	if err != nil {
		return nil, err
	}
	if isChallenge(string(raw)) {
		return nil, errors.New("服务端挑战未通过")
	}
	return raw, nil
}

// GetJSON 取接口并解析 JSON。
func (c *Client) GetJSON(ctx context.Context, action string, params map[string]string, out any) error {
	raw, err := c.Get(ctx, action, params)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("解析服务端响应失败：%w", err)
	}
	return nil
}

// CheckResult 是 check 接口的返回。
type CheckResult struct {
	OK         bool            `json:"ok"`
	HasUpdate  bool            `json:"hasUpdate"`
	Current    int             `json:"current"`
	Latest     json.RawMessage `json:"latest"`
	Notices    []Notice        `json:"notices"`
	ServerTime int64           `json:"serverTime"`
}

// flexInt 兼容服务端把整数字段写成数字或字符串两种形式。
type flexInt int64

func (f *flexInt) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	var n int64
	if err := json.Unmarshal([]byte(s), &n); err != nil {
		return err
	}
	*f = flexInt(n)
	return nil
}

// Notice 是一条公告。
type Notice struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Content  string  `json:"content"`
	Priority flexInt `json:"priority"`
	Time     flexInt `json:"time"`
	Expire   flexInt `json:"expire"`
}

// Check 查询更新与公告。
func (c *Client) Check(ctx context.Context, version, channel string) (*CheckResult, error) {
	var out CheckResult
	params := map[string]string{"version": version}
	if channel != "" {
		params["channel"] = channel
	}
	if err := c.GetJSON(ctx, "check", params, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// LinkConfigResult 是联机配置接口的返回。
type LinkConfigResult struct {
	OK              bool   `json:"ok"`
	EasyTierVersion string `json:"easyTierVersion"`
	MinVersionCode  int    `json:"minVersionCode"`
	Downloads       []struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	} `json:"downloads"`
}

// LinkConfig 查询联机组件配置。
func (c *Client) LinkConfig(ctx context.Context) (*LinkConfigResult, error) {
	var out LinkConfigResult
	if err := c.GetJSON(ctx, "link_config", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DonorsResult 是赞助名单接口的返回。
type DonorsResult struct {
	OK     bool `json:"ok"`
	Donors []struct {
		Name   string  `json:"name"`
		Amount float64 `json:"amount"`
	} `json:"donors"`
}

// Donors 查询赞助名单。
func (c *Client) Donors(ctx context.Context) (*DonorsResult, error) {
	var out DonorsResult
	if err := c.GetJSON(ctx, "donors", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Status 探测服务端是否可达。
func (c *Client) Status(ctx context.Context) (bool, error) {
	raw, err := c.Get(ctx, "check", map[string]string{"version": "0"})
	if err != nil {
		return false, err
	}
	return bytes.Contains(raw, []byte(`"ok"`)), nil
}
