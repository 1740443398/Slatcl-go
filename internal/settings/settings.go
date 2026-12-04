// Package settings 提供程序目录下的键值配置存储。
// VB 版用 Setup.ini 存少量开关；Go 版统一走 Settings.json，
// 结构简单、跨版本好迁移，读写都带文件锁与原子替换。
package settings

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Store 是配置文件的内存镜像，所有读写都是并发安全的。
type Store struct {
	mu   sync.RWMutex
	path string
	data map[string]string
}

// Open 读取 dir 下的 Settings.json。文件不存在时返回空配置，不报错。
func Open(dir string) *Store {
	s := &Store{
		path: filepath.Join(dir, "Settings.json"),
		data: make(map[string]string),
	}
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return s
	}
	// PowerShell 5.1 写 UTF-8 会带 BOM，encoding/json 不接受 BOM 开头，
	// 不剥掉会导致整个配置静默丢失（主题等设置看似"改了没生效"）。
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	// 用 map[string]string 读；历史上可能混进数字，这里宽松处理
	var loose map[string]any
	if json.Unmarshal(raw, &loose) == nil {
		for k, v := range loose {
			if v == nil {
				continue
			}
			s.data[k] = fmt.Sprint(v)
		}
	}
	return s
}

// Path 返回配置文件路径，便于界面展示「设置存在哪」。
func (s *Store) Path() string { return s.path }

// Get 取字符串配置，缺失返回空串。
func (s *Store) Get(key string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data[key]
}

// GetDefault 取配置，缺失时回落默认值。
func (s *Store) GetDefault(key, fallback string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if v, ok := s.data[key]; ok && v != "" {
		return v
	}
	return fallback
}

// Set 写一个配置并立即落盘。
func (s *Store) Set(key, value string) error {
	s.mu.Lock()
	if value == "" {
		delete(s.data, key)
	} else {
		s.data[key] = value
	}
	payload, err := s.marshalLocked()
	s.mu.Unlock()
	if err != nil {
		return err
	}
	return s.flush(payload)
}

// All 返回配置快照，调用方随便改都不影响内部状态。
func (s *Store) All() map[string]string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]string, len(s.data))
	for k, v := range s.data {
		out[k] = v
	}
	return out
}

func (s *Store) marshalLocked() ([]byte, error) {
	// 缩进输出便于用户手改；键序由 encoding/json 保证稳定
	return json.MarshalIndent(s.data, "", "  ")
}

// flush 先写同目录临时文件再 rename，避免断电时留下半截 JSON。
func (s *Store) flush(payload []byte) error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "Settings-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(payload); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, s.path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}
