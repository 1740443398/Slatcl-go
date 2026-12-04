// Java 版 Server List Ping 与基岩版 RakNet Unconnected Ping 的实现。
// 延迟、在线人数、玩家名单、MOTD、版本信息都从这里来。
package motd

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// ---- VarInt 编解码（Java 协议基础） ----

func writeVarInt(v int) []byte {
	var buf []byte
	u := uint32(v)
	for u >= 0x80 {
		buf = append(buf, byte(u&0x7F)|0x80)
		u >>= 7
	}
	return append(buf, byte(u))
}

func readVarInt(r *bufio.Reader) (int, error) {
	value, shift := 0, 0
	for {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		value |= int(b&0x7F) << shift
		if b&0x80 == 0 {
			return value, nil
		}
		shift += 7
		if shift >= 32 {
			return 0, fmt.Errorf("VarInt 过长")
		}
	}
}

// PingJava 走完整的握手 → 状态请求 → 响应流程。
func PingJava(host string, port int) (jr *JavaStatus, latencyMs int, err error) {
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	start := time.Now()
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return nil, 0, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(8 * time.Second))
	r := bufio.NewReader(conn)

	// 握手包：protocol=-1, host, port, nextState=1
	var hs []byte
	hs = append(hs, 0x00)
	hs = append(hs, writeVarInt(-1)...)
	hs = append(hs, writeVarInt(len(host))...)
	hs = append(hs, host...)
	var portBytes [2]byte
	binary.BigEndian.PutUint16(portBytes[:], uint16(port))
	hs = append(hs, portBytes[:]...)
	hs = append(hs, writeVarInt(1)...)

	// 状态请求包
	req := append(writeVarInt(len(hs)), hs...)
	req = append(req, 0x01, 0x00)
	if _, err = conn.Write(req); err != nil {
		return nil, 0, err
	}

	// 响应：长度 VarInt → 包 ID → 字符串
	if _, err = readVarInt(r); err != nil {
		return nil, 0, err
	}
	if id, err := readVarInt(r); err != nil || id != 0x00 {
		return nil, 0, fmt.Errorf("状态响应包 ID 异常")
	}
	strLen, err := readVarInt(r)
	if err != nil || strLen <= 0 || strLen > 4*1024*1024 {
		return nil, 0, fmt.Errorf("状态响应长度异常")
	}
	body := make([]byte, strLen)
	if _, err = readFullConn(r, body); err != nil {
		return nil, 0, err
	}
	latencyMs = int(time.Since(start).Milliseconds())

	var raw struct {
		Version struct {
			Name     string `json:"name"`
			Protocol int    `json:"protocol"`
		} `json:"version"`
		Players struct {
			Online int `json:"online"`
			Max    int `json:"max"`
			Sample []struct {
				Name string `json:"name"`
				ID   string `json:"id"`
			} `json:"sample"`
		} `json:"players"`
		Description json.RawMessage `json:"description"`
		Favicon     string          `json:"favicon"`
	}
	if err = json.Unmarshal(body, &raw); err != nil {
		return nil, latencyMs, fmt.Errorf("状态 JSON 解析失败：%w", err)
	}
	jr = &JavaStatus{
		Version:  raw.Version.Name,
		Protocol: raw.Version.Protocol,
		Online:   raw.Players.Online,
		Max:      raw.Players.Max,
		Favicon:  raw.Favicon,
	}
	for _, s := range raw.Players.Sample {
		jr.Sample = append(jr.Sample, Player{Name: s.Name, UUID: s.ID})
	}
	jr.MotdSpans = ParseChat(raw.Description)
	return jr, latencyMs, nil
}

// JavaStatus 是 Java 版查询结果。
type JavaStatus struct {
	Version   string
	Protocol  int
	Online    int
	Max       int
	Sample    []Player
	Favicon   string
	MotdSpans []Span
}

// Player 是玩家名单里的一行。
type Player struct {
	Name string `json:"name"`
	UUID string `json:"uuid"`
}

func readFullConn(r *bufio.Reader, buf []byte) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := r.Read(buf[total:])
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}

// RakNet magic：Unconnected Ping / Pong 共用的 16 字节常量。
var raknetMagic = [16]byte{0x00, 0xFF, 0xFF, 0x00, 0xFE, 0xFE, 0xFE, 0xFE, 0xFD, 0xFD, 0xFD, 0xFD, 0x12, 0x34, 0x56, 0x78}

// PingBedrock 发 RakNet Unconnected Ping，读回分号分隔的状态串。
func PingBedrock(host string, port int) (br *BedrockStatus, latencyMs int, err error) {
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	conn, err := net.DialTimeout("udp", addr, 5*time.Second)
	if err != nil {
		return nil, 0, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(6 * time.Second))

	start := time.Now()
	var ping []byte
	ping = append(ping, 0x01)
	var ts [8]byte
	binary.BigEndian.PutUint64(ts[:], uint64(time.Now().UnixMilli()))
	ping = append(ping, ts[:]...)
	ping = append(ping, raknetMagic[:]...)
	var guid [8]byte
	ping = append(ping, guid[:]...)
	if _, err = conn.Write(ping); err != nil {
		return nil, 0, err
	}

	resp := make([]byte, 2048)
	n, err := conn.Read(resp)
	if err != nil {
		return nil, 0, err
	}
	latencyMs = int(time.Since(start).Milliseconds())
	// 应答：0x1C + 时间 8 + magic 16 + 服务端 GUID 8 + 长度 2 + 字符串
	const payloadOff = 35
	if n < payloadOff+2 || resp[0] != 0x1C {
		return nil, latencyMs, fmt.Errorf("基岩应答格式异常")
	}
	slen := int(binary.BigEndian.Uint16(resp[payloadOff : payloadOff+2]))
	if payloadOff+2+slen > n {
		slen = n - payloadOff - 2
	}
	fields := strings.Split(string(resp[payloadOff+2:payloadOff+2+slen]), ";")
	br = &BedrockStatus{}
	if len(fields) > 0 {
		br.Edition = fields[0]
	}
	if len(fields) > 1 {
		br.MotdSpans = ParseLegacy(strings.ReplaceAll(fields[1], "§", "\u00a7"))
	}
	if len(fields) > 2 {
		br.Protocol = fields[2]
	}
	if len(fields) > 3 {
		br.Version = fields[3]
	}
	if len(fields) > 4 {
		br.Online, _ = strconv.Atoi(fields[4])
	}
	if len(fields) > 5 {
		br.Max, _ = strconv.Atoi(fields[5])
	}
	return br, latencyMs, nil
}

// BedrockStatus 是基岩版查询结果。
type BedrockStatus struct {
	Edition   string
	Version   string
	Protocol  string
	Online    int
	Max       int
	MotdSpans []Span
}
