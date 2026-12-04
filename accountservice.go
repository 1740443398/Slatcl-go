// 账号服务：离线账号与微软设备代码登录。
package main

import (
	"context"
	"os"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"slatcl-go/internal/account"
	"slatcl-go/internal/minecraft"
	"slatcl-go/internal/settings"
)

// AccountService 管理登录身份。
type AccountService struct {
	app   *application.App
	store *settings.Store

	mu  sync.Mutex
	acc *account.Store
	dir string
}

// AccountList 是账号清单。
type AccountList struct {
	Accounts []account.Account `json:"accounts"`
	Active   string            `json:"active"`
	ClientID string            `json:"clientId"`
}

func (s *AccountService) store2() *account.Store {
	dir := s.gameDir()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.acc == nil || s.dir != dir {
		s.acc = account.NewStore(dir)
		s.dir = dir
	}
	return s.acc
}

// List 返回账号与当前选中。
func (s *AccountService) List() AccountList {
	accs, active := s.store2().List()
	return AccountList{Accounts: accs, Active: active, ClientID: s.ClientID()}
}

// AddOffline 新增离线账号。
func (s *AccountService) AddOffline(name string) (*account.Account, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errText("昵称不能为空")
	}
	if len([]rune(name)) > 16 {
		return nil, errText("昵称最多 16 个字符")
	}
	a := account.Offline(name)
	if err := s.store2().Upsert(a); err != nil {
		return nil, err
	}
	return &a, nil
}

// Remove 删除账号。
func (s *AccountService) Remove(id string) error {
	return s.store2().Remove(id)
}

// SetActive 切换当前账号。
func (s *AccountService) SetActive(id string) error {
	return s.store2().SetActive(id)
}

// Active 取当前账号。
func (s *AccountService) Active() *account.Account {
	return s.store2().Active()
}

// StartMS 申请设备代码。
func (s *AccountService) StartMS() (*account.DeviceCode, error) {
	return account.StartDeviceCode(context.Background(), s.ClientID())
}

// PollMS 轮询授权结果；还在等用户时返回 nil。
func (s *AccountService) PollMS(deviceCode string) (*account.Account, error) {
	a, err := account.PollDeviceCode(context.Background(), s.ClientID(), deviceCode)
	if err != nil || a == nil {
		return nil, err
	}
	if err := s.store2().Upsert(*a); err != nil {
		return nil, err
	}
	return a, nil
}

// AuthlibInfo 是第三方认证服务器的探测结果。
type AuthlibInfo struct {
	IsAuthlib  bool   `json:"isAuthlib"`
	APIServer  string `json:"apiServer"`
	ServerName string `json:"serverName"`
	ImplName   string `json:"implementationName"`
	RawAddress string `json:"rawAddress"`
}

// DetectAuthlib 探测第三方认证服务器类型。
//
// base 传空串时返回内置的 LittleSkin，方便用户直接登录。
func (s *AccountService) DetectAuthlib(base string) AuthlibInfo {
	raw := strings.TrimSpace(base)
	if raw == "" {
		raw = "https://littleskin.cn/api/yggdrasil"
	}
	info, err := account.DetectAuthlib(context.Background(), raw)
	if err != nil {
		return AuthlibInfo{RawAddress: raw}
	}
	if info == nil {
		// 原版 Yggdrasil：地址就是 API 根
		return AuthlibInfo{IsAuthlib: false, APIServer: raw, RawAddress: raw}
	}
	return AuthlibInfo{
		IsAuthlib:  true,
		APIServer:  info.APIServer,
		ServerName: info.Meta.ServerName,
		ImplName:   info.Meta.ImplementationName,
		RawAddress: raw,
	}
}

// AddNide 用统一通行证（Yggdrasil）账号密码登录。
func (s *AccountService) AddNide(base, user, pass string) (*account.Account, error) {
	raw := strings.TrimSpace(base)
	if raw == "" {
		raw = "https://littleskin.cn/api/yggdrasil"
	}
	a, err := account.YggdrasilLogin(context.Background(), raw, user, pass)
	if err != nil {
		return nil, err
	}
	if err := s.store2().Upsert(*a); err != nil {
		return nil, err
	}
	return a, nil
}

// builtinClientID 是内置的微软应用 ID。
// 微软的刷新令牌与 Client ID 绑定，换 ID 会让已有登录全部失效，
// 所以这个值固定内置，不再开放给用户填写。
const builtinClientID = "fe72edc2-3a6f-4280-90e8-e2beb64ce7e1"

// ClientID 读微软应用 ID：优先用内置值，只有内置为空时才回退到历史配置。
func (s *AccountService) ClientID() string {
	return builtinClientID
}

// SetClientID 保留接口兼容，但不再允许改 Client ID——写进去也会被 ClientID 忽略。
func (s *AccountService) SetClientID(id string) error {
	return nil
}

// LaunchAccount 是启动页要用的身份信息。
type LaunchAccount struct {
	Name        string `json:"name"`
	UUID        string `json:"uuid"`
	AccessToken string `json:"accessToken"`
	UserType    string `json:"userType"`
	Type        string `json:"type"`
}

// ForLaunch 给启动页取身份：有微软账号用微软的，否则用离线规则。
func (s *AccountService) ForLaunch(name string) LaunchAccount {
	if a := s.store2().Active(); a != nil {
		return LaunchAccount{
			Name: a.Name, UUID: a.UUID, AccessToken: a.AccessToken,
			UserType: userTypeOf(a.Type), Type: a.Type,
		}
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Player"
	}
	return LaunchAccount{Name: name, UUID: minecraft.OfflineUUID(name), AccessToken: "0", UserType: "legacy", Type: "offline"}
}

func userTypeOf(t string) string {
	if t == "microsoft" {
		return "msa"
	}
	return "legacy"
}

func (s *AccountService) gameDir() string {
	if s.store != nil {
		if v := s.store.Get("LastGameDir"); strings.TrimSpace(v) != "" {
			if st, err := os.Stat(v); err == nil && st.IsDir() {
				return v
			}
		}
	}
	dirs := minecraft.Discover()
	if len(dirs) > 0 {
		return dirs[0].Path
	}
	return "."
}

// errText 让错误信息走 fmt，避免各处重复 import。
func errText(msg string) error { return &simpleErr{msg} }

type simpleErr struct{ s string }

func (e *simpleErr) Error() string { return e.s }
