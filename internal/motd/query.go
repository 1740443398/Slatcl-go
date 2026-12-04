// 查询编排：与 VB 版 ModMotdQuery.Query 的流程一致——
// SRV 优先 → A/AAAA/CNAME 解析 → 依次尝试 Java / 基岩，全部信息汇总进一个 Result。
package motd

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Kind 取值：auto / java / bedrock。
const (
	KindAuto    = "auto"
	KindJava    = "java"
	KindBedrock = "bedrock"
)

// Result 是一次完整查询的汇总，前端直接渲染这个结构。
type Result struct {
	Success   bool        `json:"success"`
	Error     string      `json:"error,omitempty"`
	Input     string      `json:"input"`
	Kind      string      `json:"kind"`
	Host      string      `json:"host"`
	IP        string      `json:"ip,omitempty"`
	Port      int         `json:"port"`
	SrvUsed   bool        `json:"srvUsed"`
	Records   []DnsRecord `json:"records"`
	Version   string      `json:"version,omitempty"`
	Protocol  string      `json:"protocol,omitempty"`
	Online    int         `json:"online,omitempty"`
	Max       int         `json:"max,omitempty"`
	Sample    []Player    `json:"sample,omitempty"`
	SampleCut bool        `json:"sampleCut,omitempty"`
	LatencyMs int         `json:"latencyMs"`
	Favicon   string      `json:"favicon,omitempty"`
	MotdSpans []Span      `json:"motdSpans,omitempty"`
}

// SplitHost 拆地址：去 scheme、去路径、拆 host:port。
func SplitHost(input string) (host string, port int, hasPort bool) {
	s := strings.TrimSpace(input)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	if i := strings.IndexAny(s, "/\\"); i >= 0 {
		s = s[:i]
	}
	if h, p, err := net_SplitHostPort(s); err == nil && p > 0 {
		return h, p, true
	}
	return s, 0, false
}

func net_SplitHostPort(s string) (string, int, error) {
	i := strings.LastIndex(s, ":")
	if i < 0 || strings.Contains(s, "]") && !strings.HasSuffix(s, "]") {
		return s, 0, fmt.Errorf("无端口")
	}
	if strings.Count(s, ":") > 1 && !strings.HasPrefix(s, "[") {
		return s, 0, fmt.Errorf("裸 IPv6")
	}
	host := s[:i]
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	port, err := strconv.Atoi(s[i+1:])
	if err != nil || port < 1 || port > 65535 {
		return s, 0, err
	}
	return host, port, nil
}

// Query 执行一次完整查询。错误一律收进 Result，不向上抛，前端渲染更省心。
func Query(input string, kind string) *Result {
	r := &Result{Input: strings.TrimSpace(input), Kind: kind}
	if r.Input == "" {
		r.Error = "请先填写服务器地址"
		return r
	}
	host, port, hasPort := SplitHost(r.Input)
	if host == "" {
		r.Error = "地址格式无法识别"
		return r
	}
	r.Host = host

	// 已带端口的地址不用查 SRV；纯域名先查 _minecraft._tcp.{host}
	target, targetPort := host, port
	if !hasPort {
		if srvs, err := DnsQuery("_minecraft._tcp."+host, typeSRV, 1200*time.Millisecond); err == nil && len(srvs) > 0 {
			parts := strings.SplitN(srvs[0].Data, "|", 2)
			if len(parts) == 2 {
				target = parts[0]
				p, _ := strconv.Atoi(parts[1])
				targetPort = p
				r.SrvUsed = true
				r.Records = append(r.Records, srvs...)
			}
		}
	}
	if targetPort == 0 {
		targetPort = 25565
	}
	r.Port = targetPort

	// DNS 记录汇总（SRV 之外再查 A 与 AAAA）
	{
		if recs, err := DnsQuery(host, typeA, 1200*time.Millisecond); err == nil {
			r.Records = append(r.Records, recs...)
			for _, rec := range recs {
				if rec.Type == "A" {
					r.IP = rec.Data
					break
				}
			}
		}
	}
	if recs, err := DnsQuery(host, typeAAAA, 1000*time.Millisecond); err == nil {
		r.Records = append(r.Records, recs...)
	}
	// CNAME 与 TXT 作为诊断信息一并给出
	if recs, err := DnsQuery(host, typeCNAME, 1000*time.Millisecond); err == nil {
		r.Records = append(r.Records, recs...)
	}
	if recs, err := DnsQuery(host, typeTXT, 1000*time.Millisecond); err == nil {
		r.Records = append(r.Records, recs...)
	}

	// 协议尝试顺序
	var order []string
	switch kind {
	case KindJava:
		order = []string{KindJava}
	case KindBedrock:
		order = []string{KindBedrock}
	default:
		order = []string{KindJava, KindBedrock}
	}

	for _, k := range order {
		if k == KindJava {
			if st, latency, err := PingJava(target, targetPort); err == nil {
				r.Success = true
				r.Version = st.Version
				r.Protocol = strconv.Itoa(st.Protocol)
				r.Online = st.Online
				r.Max = st.Max
				r.Sample = st.Sample
				if len(st.Sample) >= 60 {
					r.SampleCut = true
				}
				r.Favicon = st.Favicon
				r.LatencyMs = latency
				r.MotdSpans = st.MotdSpans
				return r
			} else if k == KindJava && len(order) == 1 {
				r.Error = describeJavaError(target, targetPort, err)
			}
		} else {
			if st, latency, err := PingBedrock(target, targetPort); err == nil {
				r.Success = true
				r.Version = st.Version
				r.Protocol = st.Protocol
				r.Online = st.Online
				r.Max = st.Max
				r.LatencyMs = latency
				r.MotdSpans = st.MotdSpans
				return r
			} else if len(order) == 1 {
				r.Error = fmt.Sprintf("基岩版查询失败：%v", err)
			}
		}
	}
	if r.Error == "" {
		r.Error = "Java 与基岩协议都无响应，确认地址与端口、或服务器是否在线"
	}
	return r
}

func describeJavaError(host string, port int, err error) string {
	msg := err.Error()
	if strings.Contains(msg, "connection refused") {
		return fmt.Sprintf("%s:%d 拒绝连接——端口对但服务没开，或地址写错", host, port)
	}
	if strings.Contains(msg, "timeout") || strings.Contains(msg, "i/o timeout") {
		return fmt.Sprintf("%s:%d 连接超时——可能被防火墙拦截或服务器离线", host, port)
	}
	if strings.Contains(msg, "no such host") {
		return fmt.Sprintf("域名 %s 无法解析——检查拼写或 DNS", host)
	}
	return fmt.Sprintf("Java 版查询失败：%v", err)
}
