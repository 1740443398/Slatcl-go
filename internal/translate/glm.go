// GLM（智谱开放平台）对话接口的最小封装。
// 只用到 chat/completions 一个端点，够翻译用，不引入任何 SDK。
package translate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// APIURL 是智谱的对话补全端点。
const APIURL = "https://open.bigmodel.cn/api/paas/v4/chat/completions"

// DefaultModel 是兜底模型名，用户可在设置里换。
const DefaultModel = "glm-4-flash"

// BatchSize 是一轮请求打包的条目数。18 条在 flash 模型上延迟与上下文都比较稳。
const BatchSize = 18

// Client 是一个配置好的 GLM 调用器。
type Client struct {
	APIKey string
	Model  string
	HTTP   *http.Client
}

// NewClient 构造客户端，空模型名回落默认值。
func NewClient(key, model string) *Client {
	if strings.TrimSpace(model) == "" {
		model = DefaultModel
	}
	return &Client{
		APIKey: strings.TrimSpace(key),
		Model:  strings.TrimSpace(model),
		HTTP:   &http.Client{Timeout: 120 * time.Second},
	}
}

// Chat 发一轮对话，返回助手正文。
func (c *Client) Chat(system, user string) (string, error) {
	if c.APIKey == "" {
		return "", errors.New("还没有填写 GLM API Key，先到「翻译 Key 设置」里填一个")
	}

	type message struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	msgs := make([]message, 0, 2)
	if strings.TrimSpace(system) != "" {
		msgs = append(msgs, message{Role: "system", Content: system})
	}
	msgs = append(msgs, message{Role: "user", Content: user})

	body, err := json.Marshal(map[string]any{
		"model":       c.Model,
		"messages":    msgs,
		"temperature": 0.2,
		"stream":      false,
	})
	if err != nil {
		return "", err
	}

	req, err := http.NewRequest(http.MethodPost, APIURL, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.APIKey)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("请求 GLM 失败：%w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GLM 返回 %d：%s", resp.StatusCode, shorten(string(raw), 180))
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("解析 GLM 响应失败：%w", err)
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("GLM 没有返回任何内容")
	}
	out := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if out == "" {
		return "", errors.New("GLM 返回的内容为空")
	}
	return out, nil
}

// TranslateTexts 逐批翻译，返回与输入等长的结果切片。
// 某一批失败时该批保留原文，不中断整体流程；进度回调参数为 (已完成, 总数)。
func (c *Client) TranslateTexts(texts []string, target string, onProgress func(done, total int)) []string {
	out := make([]string, len(texts))
	copy(out, texts)

	system := "你是 Minecraft 模组本地化译者。把用户给出的条目翻译成" + target + "。" +
		"只输出一个 JSON 对象，键必须与输入编号完全一致，值为译文，不要任何解释、不要代码块围栏。" +
		"保留原文里的格式占位符（如 %s、%d、{0}、\\n、§a 颜色码）与专有名词不译。"

	for start := 0; start < len(texts); start += BatchSize {
		end := start + BatchSize
		if end > len(texts) {
			end = len(texts)
		}
		payload, ids := buildPayload(texts[start:end], start)

		if ans, err := c.Chat(system, payload); err == nil {
			backfill(out, start, ans, ids)
		}

		if onProgress != nil {
			onProgress(end, len(texts))
		}
	}
	return out
}

// buildPayload 手工拼有序 JSON（"0": "...", "1": "..."），
// 顺便返回本轮涉及的全局下标，回填时不用再算偏移。
func buildPayload(chunk []string, offset int) (string, []int) {
	var b strings.Builder
	ids := make([]int, 0, len(chunk))
	b.WriteByte('{')
	for i, text := range chunk {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.Quote(strconv.Itoa(offset + i)))
		b.WriteByte(':')
		b.WriteString(strconv.Quote(text))
		ids = append(ids, offset+i)
	}
	b.WriteByte('}')
	return b.String(), ids
}

// backfill 解析模型返回的对象并回填。模型偶尔会包 ```json 围栏，
// 也可能在前后加一句解释，所以先剥围栏再退化成「截首尾大括号」。
func backfill(out []string, offset int, answer string, ids []int) {
	cleaned := stripFence(answer)
	var got map[string]any
	if err := json.Unmarshal([]byte(cleaned), &got); err != nil {
		s := strings.Index(cleaned, "{")
		e := strings.LastIndex(cleaned, "}")
		if s < 0 || e <= s {
			return
		}
		if err := json.Unmarshal([]byte(cleaned[s:e+1]), &got); err != nil {
			return
		}
	}

	// 按输入的全局下标精确回填；模型改顺序或漏条目都不影响结果
	for _, id := range ids {
		v, ok := got[strconv.Itoa(id)]
		if !ok {
			continue
		}
		text, ok := v.(string)
		if !ok || strings.TrimSpace(text) == "" {
			continue
		}
		out[id] = text
	}
}

func stripFence(s string) string {
	t := strings.TrimSpace(s)
	if strings.HasPrefix(t, "```") {
		if nl := strings.IndexByte(t, '\n'); nl > 0 {
			t = t[nl+1:]
		}
		t = strings.TrimSuffix(strings.TrimSpace(t), "```")
	}
	return strings.TrimSpace(t)
}

func shorten(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

// Targets 是界面上的目标语言选项，值与生成的文件名一致。
var Targets = []struct {
	Label string `json:"label"`
	Code  string `json:"code"`
}{
	{"简体中文", "zh_cn"},
	{"繁体中文", "zh_tw"},
	{"英语", "en_us"},
	{"日语", "ja_jp"},
	{"韩语", "ko_kr"},
}

// TargetByCode 把语言代码翻成提示词里的语言名，找不到就用中文。
func TargetByCode(code string) string {
	switch strings.ToLower(code) {
	case "zh_cn":
		return "简体中文"
	case "zh_tw":
		return "繁体中文"
	case "en_us":
		return "英语"
	case "ja_jp":
		return "日语"
	case "ko_kr":
		return "韩语"
	default:
		return "简体中文"
	}
}
