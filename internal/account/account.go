// Package account 管理离线账号与微软账号。
//
// 微软登录走设备代码流（device code）：启动器显示一串码，用户在手机或浏览器
// 上输入即可，不需要内嵌登录页，也不用处理密码与二步验证。
// 需要用户自备 Azure 应用的客户端 ID（设置页可填），这一点和官方启动器一致。
package account

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"slatcl-go/internal/fetch"
	"slatcl-go/internal/minecraft"
)

// Account 是一个登录身份。
type Account struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	UUID         string    `json:"uuid"`
	Type         string    `json:"type"` // offline / microsoft / nide
	AccessToken  string    `json:"accessToken,omitempty"`
	RefreshToken string    `json:"refreshToken,omitempty"`
	ClientToken  string    `json:"clientToken,omitempty"`
	Expires      time.Time `json:"expires,omitempty"`
	SkinURL      string    `json:"skinUrl,omitempty"`
	Added        time.Time `json:"added"`
}

type storeFile struct {
	Active   string    `json:"active"`
	Accounts []Account `json:"accounts"`
}

// Store 是账号清单，落在 PCL/accounts.json。
type Store struct {
	path string
}

// NewStore 绑定到游戏目录下的元数据文件。
func NewStore(gameDir string) *Store {
	return &Store{path: filepath.Join(gameDir, "PCL", "accounts.json")}
}

func (s *Store) load() storeFile {
	var f storeFile
	raw, err := os.ReadFile(s.path)
	if err == nil {
		_ = json.Unmarshal(raw, &f)
	}
	if f.Accounts == nil {
		f.Accounts = []Account{}
	}
	return f
}

func (s *Store) save(f storeFile) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// List 返回账号与当前选中项。
func (s *Store) List() ([]Account, string) {
	f := s.load()
	return f.Accounts, f.Active
}

// Upsert 新增或更新一个账号，并设为当前。
func (s *Store) Upsert(a Account) error {
	f := s.load()
	if a.Added.IsZero() {
		a.Added = time.Now()
	}
	found := false
	for i := range f.Accounts {
		if f.Accounts[i].ID == a.ID {
			f.Accounts[i] = a
			found = true
			break
		}
	}
	if !found {
		f.Accounts = append(f.Accounts, a)
	}
	f.Active = a.ID
	return s.save(f)
}

// SetActive 切换当前账号。
func (s *Store) SetActive(id string) error {
	f := s.load()
	for _, a := range f.Accounts {
		if a.ID == id {
			f.Active = id
			return s.save(f)
		}
	}
	return fmt.Errorf("账号不存在")
}

// Remove 删除账号。
func (s *Store) Remove(id string) error {
	f := s.load()
	out := f.Accounts[:0]
	for _, a := range f.Accounts {
		if a.ID != id {
			out = append(out, a)
		}
	}
	f.Accounts = out
	if f.Active == id {
		f.Active = ""
		if len(out) > 0 {
			f.Active = out[0].ID
		}
	}
	return s.save(f)
}

// Active 取当前账号，没有则返回 nil。
func (s *Store) Active() *Account {
	f := s.load()
	for i := range f.Accounts {
		if f.Accounts[i].ID == f.Active {
			return &f.Accounts[i]
		}
	}
	return nil
}

// Offline 生成一个离线账号，UUID 用离线算法（与服务器一致）。
func Offline(name string) Account {
	name = strings.TrimSpace(name)
	uuid := minecraft.OfflineUUID(name)
	return Account{
		ID:    "offline:" + name,
		Name:  name,
		UUID:  uuid,
		Type:  "offline",
		Added: time.Now(),
	}
}

// DeviceCode 是设备代码流的首屏信息，直接展示给用户。
type DeviceCode struct {
	DeviceCode      string `json:"deviceCode"`
	UserCode        string `json:"userCode"`
	VerificationURI string `json:"verificationUri"`
	ExpiresIn       int    `json:"expiresIn"`
	Interval        int    `json:"interval"`
	Message         string `json:"message"`
}

const (
	deviceCodeURL = "https://login.microsoftonline.com/consumers/oauth2/v2.0/devicecode"
	tokenURL      = "https://login.microsoftonline.com/consumers/oauth2/v2.0/token"
	scope         = "XboxLive.signin offline_access"
)

func postForm(ctx context.Context, u string, form url.Values, out any) error {
	req, err := newFormReq(ctx, u, form)
	if err != nil {
		return err
	}
	resp, err := fetch.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		return fmt.Errorf("%s", strings.TrimSpace(string(raw)))
	}
	return json.Unmarshal(raw, out)
}

// StartDeviceCode 向微软申请一个用户码。
func StartDeviceCode(ctx context.Context, clientID string) (*DeviceCode, error) {
	if clientID == "" {
		return nil, fmt.Errorf("请先在设置里填写 Azure 客户端 ID")
	}
	form := url.Values{}
	form.Set("client_id", clientID)
	form.Set("scope", scope)
	var out DeviceCode
	if err := postForm(ctx, deviceCodeURL, form, &out); err != nil {
		return nil, fmt.Errorf("申请登录码失败：%w", err)
	}
	if out.Interval <= 0 {
		out.Interval = 5
	}
	return &out, nil
}

// PollDeviceCode 轮询直到用户完成授权，随后一路换到 Minecraft 令牌。
// 返回 (nil, nil) 表示还在等用户操作。
func PollDeviceCode(ctx context.Context, clientID, deviceCode string) (*Account, error) {
	form := url.Values{}
	form.Set("client_id", clientID)
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:device_code")
	form.Set("device_code", deviceCode)

	var tok struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		Error        string `json:"error"`
		ExpiresIn    int    `json:"expires_in"`
	}
	if err := postForm(ctx, tokenURL, form, &tok); err != nil {
		msg := err.Error()
		switch {
		case strings.Contains(msg, "authorization_pending"):
			return nil, nil
		case strings.Contains(msg, "slow_down"):
			return nil, nil
		case strings.Contains(msg, "expired_token"):
			return nil, fmt.Errorf("登录码已过期，请重新点一次登录")
		case strings.Contains(msg, "authorization_declined"):
			return nil, fmt.Errorf("你取消了这次授权")
		case strings.Contains(msg, "bad_verification_code"):
			return nil, fmt.Errorf("登录码无效，请重新点一次登录")
		default:
			return nil, err
		}
	}
	if tok.AccessToken == "" {
		return nil, nil
	}
	return exchange(ctx, tok.AccessToken, tok.RefreshToken)
}

// Refresh 用刷新令牌续期。
func Refresh(ctx context.Context, clientID string, a Account) (*Account, error) {
	if clientID == "" || a.RefreshToken == "" {
		return nil, fmt.Errorf("这个账号无法续期，请重新登录")
	}
	form := url.Values{}
	form.Set("client_id", clientID)
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", a.RefreshToken)
	var tok struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := postForm(ctx, tokenURL, form, &tok); err != nil {
		return nil, err
	}
	next, err := exchange(ctx, tok.AccessToken, firstNonEmpty(tok.RefreshToken, a.RefreshToken))
	if err != nil {
		return nil, err
	}
	next.Added = a.Added
	return next, nil
}

// exchange 走 Xbox Live → XSTS → Minecraft 三步换令牌。
func exchange(ctx context.Context, msToken, refresh string) (*Account, error) {
	type xblResp struct {
		Token string `json:"Token"`
	}

	var xbl xblResp
	// RPS 必须是 "d=<token>"，微软这一步对前缀很严格，少写 d= 会直接 400
	err := fetch.PostJSON(ctx, "https://user.auth.xboxlive.com/user/authenticate", map[string]any{
		"Properties": map[string]any{
			"AuthMethod": "RPS",
			"SiteName":   "user.auth.xboxlive.com",
			"RPS":        "d=" + msToken,
		},
		"RelyingParty": "http://auth.xboxlive.com",
		"TokenType":    "JWT",
	}, &xbl, nil)
	if err != nil {
		return nil, fmt.Errorf("Xbox Live 认证失败：%w", err)
	}
	if xbl.Token == "" {
		return nil, fmt.Errorf("Xbox Live 没有返回令牌")
	}

	var xsts struct {
		Token         string `json:"Token"`
		DisplayClaims struct {
			XUI []struct {
				UHS string `json:"uhs"`
			} `json:"xui"`
		} `json:"DisplayClaims"`
	}
	err = fetch.PostJSON(ctx, "https://xsts.auth.xboxlive.com/xsts/authorize", map[string]any{
		"Properties": map[string]any{
			"SandboxId":  "RETAIL",
			"UserTokens": []string{xbl.Token},
		},
		"RelyingParty": "rp://api.minecraftservices.com/",
		"TokenType":    "JWT",
	}, &xsts, nil)
	if err != nil {
		msg := err.Error()
		switch {
		case strings.Contains(msg, "2148916233"):
			return nil, fmt.Errorf("这个微软账号还没有 Xbox 档案，请先到 xbox.com 创建档案后重试")
		case strings.Contains(msg, "2148916235"):
			return nil, fmt.Errorf("该账号所在地区不支持 Xbox Live")
		case strings.Contains(msg, "2148916238"):
			return nil, fmt.Errorf("该账号是未成年人账号，需要先加入家庭组")
		default:
			return nil, fmt.Errorf("XSTS 授权失败（账号可能没有 Xbox 档案）：%s", msg)
		}
	}
	if len(xsts.DisplayClaims.XUI) == 0 {
		return nil, fmt.Errorf("XSTS 没有返回用户哈希")
	}
	uhs := xsts.DisplayClaims.XUI[0].UHS

	var mc struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	err = fetch.PostJSON(ctx, "https://api.minecraftservices.com/authentication/login_with_xbox",
		map[string]any{"identityToken": "XBL3.0 x=" + uhs + ";" + xsts.Token}, &mc, nil)
	if err != nil {
		return nil, fmt.Errorf("Minecraft 认证失败：%w", err)
	}

	var prof struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Skins []struct {
			URL string `json:"url"`
		} `json:"skins"`
	}
	req, err := newBearerReq(ctx, "https://api.minecraftservices.com/minecraft/profile", mc.AccessToken)
	if err != nil {
		return nil, err
	}
	if resp, err := fetch.Client.Do(req); err == nil {
		defer resp.Body.Close()
		if resp.StatusCode == 404 {
			return nil, fmt.Errorf("这个微软账号还没有购买 Minecraft")
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = json.Unmarshal(body, &prof)
	}
	if prof.Name == "" {
		return nil, fmt.Errorf("取不到 Minecraft 档案，请确认账号已拥有游戏")
	}

	a := Account{
		ID:           "ms:" + prof.ID,
		Name:         prof.Name,
		UUID:         prof.ID,
		Type:         "microsoft",
		AccessToken:  mc.AccessToken,
		RefreshToken: refresh,
		Added:        time.Now(),
	}
	if mc.ExpiresIn > 0 {
		a.Expires = time.Now().Add(time.Duration(mc.ExpiresIn) * time.Second)
	}
	if len(prof.Skins) > 0 {
		a.SkinURL = prof.Skins[0].URL
	}
	return &a, nil
}

func newFormReq(ctx context.Context, u string, form url.Values) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", fetch.UA)
	return req, nil
}

func newBearerReq(ctx context.Context, u, token string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", fetch.UA)
	return req, nil
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}
