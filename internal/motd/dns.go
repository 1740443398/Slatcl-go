// Package motd 提供轻量 DNS 客户端：手工组装 UDP:53 查询报文，
// 支持 A/AAAA/CNAME/TXT/SRV 记录；响应带 TC（截断）标志时回退 TCP 重查。
package motd

import (
	"encoding/binary"
	"fmt"
	"math/rand"
	"net"
	"strconv"
	"strings"
	"time"
)

// DnsRecord 是一条解析出的资源记录。
type DnsRecord struct {
	Type string // A / AAAA / CNAME / TXT / SRV
	Name string // 记录名
	Data string // A=点分 IP，AAAA=冒号 IPv6，CNAME=域名，TXT=文本，SRV=target|port|priority|weight
}

const (
	typeA     = 1
	typeCNAME = 5
	typeTXT   = 16
	typeAAAA  = 28
	typeSRV   = 33
)

// DnsQuery 对指定记录类型发起查询。超时与重试都控制在内，
// 主 DNS 失败时回退到 223.5.5.5（阿里公共 DNS）。
func DnsQuery(name string, qtype uint16, timeout time.Duration) ([]DnsRecord, error) {
	if recs, err := dnsQueryOne("223.5.5.5", name, qtype, timeout); err == nil {
		return recs, nil
	}
	return dnsQueryOne("119.29.29.29", name, qtype, timeout)
}

// dnsQueryOne 先试 UDP，遇到截断（TC）再用 TCP 重试。
func dnsQueryOne(server, name string, qtype uint16, timeout time.Duration) ([]DnsRecord, error) {
	recs, tc, err := dnsUDP(server, name, qtype, timeout)
	if err == nil && !tc {
		return recs, nil
	}
	return dnsTCP(server, name, qtype, timeout)
}

func buildQuestion(name string, qtype uint16) []byte {
	var buf []byte
	buf = binary.BigEndian.AppendUint16(buf, uint16(rand.Intn(0xffff)+1))
	buf = binary.BigEndian.AppendUint16(buf, 0x0100) // RD
	buf = binary.BigEndian.AppendUint16(buf, 1)      // 1 问
	buf = binary.BigEndian.AppendUint16(buf, 0)
	buf = binary.BigEndian.AppendUint16(buf, 0)
	buf = binary.BigEndian.AppendUint16(buf, 0)
	for _, label := range strings.Split(strings.TrimSuffix(name, "."), ".") {
		if label == "" {
			continue
		}
		buf = append(buf, byte(len(label)))
		buf = append(buf, []byte(label)...)
	}
	buf = append(buf, 0)
	buf = binary.BigEndian.AppendUint16(buf, qtype)
	buf = binary.BigEndian.AppendUint16(buf, 1) // IN
	return buf
}

func dnsUDP(server, name string, qtype uint16, timeout time.Duration) (recs []DnsRecord, truncated bool, err error) {
	conn, e := net.DialTimeout("udp", net.JoinHostPort(server, "53"), timeout)
	if e != nil {
		return nil, false, e
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if _, e = conn.Write(buildQuestion(name, qtype)); e != nil {
		return nil, false, e
	}
	resp := make([]byte, 4096)
	n, e := conn.Read(resp)
	if e != nil {
		return nil, false, e
	}
	recs, truncated, err = parseResponse(resp[:n], true)
	return recs, truncated, err
}

func dnsTCP(server, name string, qtype uint16, timeout time.Duration) ([]DnsRecord, error) {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(server, "53"), timeout)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	q := binary.BigEndian.AppendUint16(nil, uint16(len(buildQuestion(name, qtype))))
	q = append(q, buildQuestion(name, qtype)...)
	if _, err = conn.Write(q); err != nil {
		return nil, err
	}
	var lenBuf [2]byte
	if _, err = readFull(conn, lenBuf[:]); err != nil {
		return nil, err
	}
	body := make([]byte, binary.BigEndian.Uint16(lenBuf[:]))
	if _, err = readFull(conn, body); err != nil {
		return nil, err
	}
	recs, _, err := parseResponse(body, false)
	return recs, err
}

func readFull(conn net.Conn, buf []byte) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := conn.Read(buf[total:])
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}

// parseResponse 解析 DNS 应答。allowCompress=true 时名字压缩指针按整包解释。
func parseResponse(resp []byte, allowCompress bool) (recs []DnsRecord, truncated bool, err error) {
	if len(resp) < 12 {
		return nil, false, fmt.Errorf("应答过短")
	}
	flags := binary.BigEndian.Uint16(resp[2:])
	truncated = flags&0x0200 != 0
	rcode := int(flags & 0x000f)
	if rcode != 0 {
		return nil, truncated, fmt.Errorf("DNS 返回码 %d", rcode)
	}
	qd := int(binary.BigEndian.Uint16(resp[4:]))
	an := int(binary.BigEndian.Uint16(resp[6:]))
	off := 12
	// 跳过问题区：域名 + 类型(2) + 类别(4 的后两位)，域名长度不能丢
	for i := 0; i < qd && off < len(resp); i++ {
		n, err2 := skipName(resp, off)
		if err2 != nil {
			return nil, truncated, err2
		}
		off += n + 4
	}
	for i := 0; i < an && off+10 <= len(resp); i++ {
		name, err2 := readName(resp, off)
		if err2 != nil {
			return nil, truncated, err2
		}
		off += name.consumed
		if off+10 > len(resp) {
			break
		}
		rtype := binary.BigEndian.Uint16(resp[off:])
		off += 8
		rdlen := int(binary.BigEndian.Uint16(resp[off:]))
		off += 2
		if off+rdlen > len(resp) {
			break
		}
		if data, ok := decodeRdata(resp, off, rdlen, rtype); ok {
			recs = append(recs, DnsRecord{Type: typeName(rtype), Name: name.value, Data: data})
		}
		off += rdlen
	}
	if len(recs) == 0 && !truncated {
		return nil, truncated, fmt.Errorf("无应答记录")
	}
	return recs, truncated, nil
}

func typeName(t uint16) string {
	switch t {
	case typeA:
		return "A"
	case typeAAAA:
		return "AAAA"
	case typeCNAME:
		return "CNAME"
	case typeTXT:
		return "TXT"
	case typeSRV:
		return "SRV"
	}
	return "OTHER"
}

// decodeRdata 把各类型 RDATA 转成可读字符串。
func decodeRdata(resp []byte, off, rdlen int, rtype uint16) (string, bool) {
	rdata := resp[off : off+rdlen]
	switch rtype {
	case typeA:
		if rdlen == 4 {
			return strconv.Itoa(int(rdata[0])) + "." + strconv.Itoa(int(rdata[1])) + "." +
				strconv.Itoa(int(rdata[2])) + "." + strconv.Itoa(int(rdata[3])), true
		}
	case typeAAAA:
		if rdlen == 16 {
			parts := make([]string, 8)
			for i := 0; i < 8; i++ {
				parts[i] = fmt.Sprintf("%x", binary.BigEndian.Uint16(rdata[i*2:]))
			}
			return strings.Join(parts, ":"), true
		}
	case typeCNAME:
		if n, err := readName(resp, off); err == nil {
			return n.value, true
		}
	case typeTXT:
		var sb strings.Builder
		p := 0
		for p+1 <= rdlen {
			l := int(rdata[p])
			p++
			if p+l > rdlen {
				break
			}
			sb.Write(rdata[p : p+l])
			p += l
		}
		return sb.String(), true
	case typeSRV:
		if rdlen >= 7 {
			prio := binary.BigEndian.Uint16(rdata[0:2])
			weight := binary.BigEndian.Uint16(rdata[2:4])
			port := binary.BigEndian.Uint16(rdata[4:6])
			if n, err := readName(resp, off+6); err == nil {
				return n.value + "|" + strconv.Itoa(int(port)) + "|" +
					strconv.Itoa(int(prio)) + "|" + strconv.Itoa(int(weight)), true
			}
		}
	}
	return "", false
}

type parsedName struct {
	value    string
	consumed int
}

// readName 读一个（可能带压缩指针的）域名。
func readName(msg []byte, off int) (parsedName, error) {
	var labels []string
	pos := off
	jumped := false
	consumed := 0
	for step := 0; step < 128; step++ {
		if pos >= len(msg) {
			return parsedName{}, fmt.Errorf("域名越界")
		}
		l := int(msg[pos])
		if l == 0 {
			if !jumped {
				consumed = pos + 1 - off
			}
			return parsedName{value: strings.Join(labels, "."), consumed: consumed}, nil
		}
		if l&0xC0 == 0xC0 {
			if pos+1 >= len(msg) {
				return parsedName{}, fmt.Errorf("压缩指针越界")
			}
			ptr := int(binary.BigEndian.Uint16(msg[pos:]) & 0x3FFF)
			if !jumped {
				consumed = pos + 2 - off
			}
			jumped = true
			pos = ptr
			continue
		}
		if pos+1+l > len(msg) {
			return parsedName{}, fmt.Errorf("标签越界")
		}
		labels = append(labels, string(msg[pos+1:pos+1+l]))
		pos += 1 + l
	}
	return parsedName{}, fmt.Errorf("域名解析步数超限")
}

func skipName(msg []byte, off int) (int, error) {
	n, err := readName(msg, off)
	if err != nil {
		return 0, err
	}
	return n.consumed, nil
}
