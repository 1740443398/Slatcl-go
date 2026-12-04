package account

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// 统一通行证（Yggdrasil / Authlib Injector）第三方登录。
//
// 对应 net 版的 PageLoginNide（统一通行证）与 PageLoginAuth（Yggdrasil 认证服务器）。
// 流程：用户名密码 → Yggdrasil authenticate → accessToken → 拉取 profile → 生成账号。

// YggdrasilError 是第三方登录返回的错误。
type YggdrasilError struct {
	Cause     string `json:"cause"`
	Reason    string `json:"reason"`
	ErrorCode string `json:"errorCode"`
	Message   string `json:"message"`
}

func (e *YggdrasilError) Error() string {
	if e.Reason != "" {
		return e.Reason
	}
	if e.Message != "" {
		return e.Message
	}
	return e.Cause
}

// authResponse 是 authenticate 接口的返回。
type authResponse struct {
	AccessToken string `json:"accessToken"`
	ClientToken string `json:"clientToken"`
	User        struct {
		ID         string `json:"id"`
		Properties []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"properties"`
	} `json:"user"`
}

// profileResponse 是 profile 接口的返回。
type profileResponse struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	SkinURL string `json:"skinUrl"`
	Skin    struct {
		URL string `json:"url"`
	} `json:"skin"`
}

// AuthlibInjector 是 Authlib Injector 格式的认证服务器配置。
type AuthlibInjector struct {
	APIServer string `json:"apiServer"`
	Meta      struct {
		ServerName         string              `json:"serverName"`
		ImplementationName string              `json:"implementationName"`
		Links              []map[string]string `json:"links"`
	} `json:"meta"`
}

// DetectAuthlib 探测给定地址是否为 Authlib Injector 认证服务器。
// 是则返回其配置，不是则返回 nil（说明是原版 Yggdrasil）。
func DetectAuthlib(ctx context.Context, base string) (*AuthlibInjector, error) {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return nil, errors.New("服务器地址不能为空")
	}
	// Authlib Injector 在根路径提供 /.well-known/openid-configuration
	var out AuthlibInjector
	url := base + "/.well-known/openid-configuration"
	if err := getJSON(ctx, url, &out); err == nil && out.APIServer != "" {
		return &out, nil
	}
	// 退一步，直接试根路径
	out = AuthlibInjector{}
	if err := getJSON(ctx, base, &out); err == nil && out.APIServer != "" {
		return &out, nil
	}
	return nil, nil
}

// YggdrasilLogin 用用户名密码登录 Yggdrasil 系认证服务器。
//
// base 是认证服务器根地址（LittleSkin 那种）或 Authlib Injector 的 apiServer。
// 返回带 accessToken 的账号，Type 固定为 "nide"（统一通行证）。
func YggdrasilLogin(ctx context.Context, base, user, pass string) (*Account, error) {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return nil, errors.New("认证服务器地址不能为空")
	}
	if user == "" || pass == "" {
		return nil, errors.New("用户名和密码不能为空")
	}

	// 认证端点：原版 Yggdrasil 是 /authserver/authenticate
	authURL := base + "/authserver/authenticate"
	form := url.Values{}
	form.Set("username", user)
	form.Set("password", pass)
	form.Set("clientToken", "slatcl")
	form.Set("requestUser", "true")

	var auth authResponse
	if err := postForm(ctx, authURL, form, &auth); err != nil {
		return nil, err
	}
	if auth.AccessToken == "" {
		return nil, errors.New("认证失败：服务端没有返回访问令牌")
	}

	// 拉 profile 拿皮肤
	profURL := base + "/sessionserver/session/minecraft/profile/" + url.PathEscape(auth.User.ID)
	var prof profileResponse
	_ = getJSON(ctx, profURL, &prof)

	name := prof.Name
	if name == "" {
		name = user
	}
	// 取 properties 里的 preferred_name 之类
	for _, p := range auth.User.Properties {
		if p.Name == "preferred_name" && p.Value != "" {
			name = p.Value
		}
	}

	skin := prof.SkinURL
	if skin == "" && prof.Skin.URL != "" {
		skin = prof.Skin.URL
	}

	return &Account{
		ID:          "nide:" + base + ":" + user,
		Name:        name,
		UUID:        auth.User.ID,
		Type:        "nide",
		AccessToken: auth.AccessToken,
		ClientToken: auth.ClientToken,
		SkinURL:     skin,
		Added:       time.Now(),
	}, nil
}

// YggdrasilRefresh 刷新统一通行证的访问令牌。
func YggdrasilRefresh(ctx context.Context, base string, a Account) (*Account, error) {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if a.RefreshToken == "" {
		return nil, errors.New("没有刷新令牌，需要重新登录")
	}
	form := url.Values{}
	form.Set("accessToken", a.AccessToken)
	form.Set("clientToken", a.ClientToken)
	form.Set("grantType", "refresh_token")
	form.Set("refreshToken", a.RefreshToken)

	var auth authResponse
	if err := postForm(ctx, base+"/authserver/refresh", form, &auth); err != nil {
		return nil, err
	}
	a.AccessToken = auth.AccessToken
	a.Expires = time.Now().Add(2 * time.Hour)
	return &a, nil
}

// getJSON 走 GET 拉 JSON。
func getJSON(ctx context.Context, u string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "SLATCL-Go/1.0")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("服务端返回 %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
