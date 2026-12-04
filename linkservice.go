// 联机服务：发现局域网世界、列出本机地址、探测直连端口。
package main

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"slatcl-go/internal/link"
)

// LinkService 维护局域网世界的发现状态。
type LinkService struct {
	app *application.App

	mu     sync.Mutex
	cancel context.CancelFunc
	worlds map[string]link.World
	err    string
}

// CheckResult 是端口探测结果。
type CheckResult struct {
	OK        bool   `json:"ok"`
	LatencyMS int64  `json:"latencyMs"`
	Error     string `json:"error,omitempty"`
}

// Start 开始监听局域网广播。重复调用不会开第二条监听。
func (s *LinkService) Start() error {
	s.mu.Lock()
	if s.cancel != nil {
		s.mu.Unlock()
		return nil
	}
	if s.worlds == nil {
		s.worlds = map[string]link.World{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.err = ""
	s.mu.Unlock()

	go func() {
		err := link.Listen(ctx, func(w link.World) {
			s.mu.Lock()
			s.worlds[w.Key] = w
			s.mu.Unlock()
			s.app.Event.Emit("link:world", w)
		})
		s.mu.Lock()
		s.cancel = nil
		if err != nil {
			s.err = err.Error()
		}
		s.mu.Unlock()
		if err != nil {
			s.app.Event.Emit("link:error", map[string]any{"error": err.Error()})
		}
	}()
	return nil
}

// Stop 停止监听。
func (s *LinkService) Stop() {
	s.mu.Lock()
	c := s.cancel
	s.cancel = nil
	s.mu.Unlock()
	if c != nil {
		c()
	}
}

// Worlds 返回已发现的世界（3 分钟内见过的）。
func (s *LinkService) Worlds() []link.World {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]link.World, 0, len(s.worlds))
	now := time.Now()
	for k, w := range s.worlds {
		if now.Sub(w.Seen) > 3*time.Minute {
			delete(s.worlds, k)
			continue
		}
		out = append(out, w)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Seen.After(out[j].Seen) })
	return out
}

// Err 返回监听失败的原因（例如组播被占用）。
func (s *LinkService) Err() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// LocalIPv4 列出本机局域网地址，用来告诉朋友连哪个。
func (s *LinkService) LocalIPv4() []string {
	ips := link.LocalIPv4()
	sort.Strings(ips)
	return ips
}

// Check 探测一个地址是否可连。
func (s *LinkService) Check(addr string) CheckResult {
	d, err := link.CheckPort(addr, 3*time.Second)
	if err != nil {
		return CheckResult{OK: false, Error: err.Error()}
	}
	return CheckResult{OK: true, LatencyMS: d.Milliseconds()}
}
