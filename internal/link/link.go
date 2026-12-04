// Package link 负责联机侧的本地能力：发现局域网世界、列出本机地址、探测端口。
package link

import (
	"context"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"sync"
	"time"
)

// World 是一个在局域网里广播出来的世界。
type World struct {
	MOTD string    `json:"motd"`
	Port int       `json:"port"`
	Addr string    `json:"addr"`
	Seen time.Time `json:"seen"`
	Key  string    `json:"key"`
}

var (
	reMOTD = regexp.MustCompile(`\[MOTD\](.*?)\[/MOTD\]`)
	reAD   = regexp.MustCompile(`\[AD\](.*?)\[/AD\]`)
)

// Listen 监听 Minecraft 的局域网广播组 224.0.2.60:4445。
// 游戏里「对局域网开放」时，客户端会往这个组播地址发一条带端口的数据包。
func Listen(ctx context.Context, onWorld func(World)) error {
	group := &net.UDPAddr{IP: net.IPv4(224, 0, 2, 60), Port: 4445}
	conn, err := net.ListenMulticastUDP("udp4", nil, group)
	if err != nil {
		return fmt.Errorf("无法监听局域网广播：%w", err)
	}
	defer conn.Close()
	_ = conn.SetReadBuffer(1 << 16)

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	buf := make([]byte, 2048)
	seen := map[string]time.Time{}
	var mu sync.Mutex

	for {
		n, src, err := conn.ReadFromUDP(buf)
		if err != nil {
			return nil // 关闭时正常退出
		}
		msg := string(buf[:n])
		port := 25565
		if m := reAD.FindStringSubmatch(msg); len(m) > 1 {
			if p, err := strconv.Atoi(m[1]); err == nil && p > 0 && p < 65536 {
				port = p
			}
		}
		motd := "Minecraft 世界"
		if m := reMOTD.FindStringSubmatch(msg); len(m) > 1 && m[1] != "" {
			motd = m[1]
		}
		host := src.IP.String()
		key := fmt.Sprintf("%s:%d", host, port)

		mu.Lock()
		last, ok := seen[key]
		seen[key] = time.Now()
		mu.Unlock()
		if ok && time.Since(last) < 3*time.Second {
			continue
		}

		if onWorld != nil {
			onWorld(World{MOTD: motd, Port: port, Addr: key, Seen: time.Now(), Key: key})
		}
	}
}

// LocalIPv4 返回本机的局域网 IPv4 地址（去掉回环与虚拟网卡常见网段）。
func LocalIPv4() []string {
	out := []string{}
	ifaces, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, ifi := range ifaces {
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifi.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipnet.IP.To4()
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			out = append(out, ip.String())
		}
	}
	return out
}

// CheckPort 探测一个地址能不能连上，返回耗时。
func CheckPort(addr string, timeout time.Duration) (time.Duration, error) {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	start := time.Now()
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return 0, err
	}
	conn.Close()
	return time.Since(start), nil
}
