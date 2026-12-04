// Package pcl3api 的社区能力：反馈、新功能投票、回声洞。
//
// 服务端这几个接口是 POST 表单，但 Byethost 的 JS 挑战对 GET 同样有效，
// 所以先用 GET 探一次拿到 cookie，再用 POST 提交；POST 失败会自动重试一次。
package pcl3api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// PostJSON 以表单方式提交一个接口并解析 JSON。
func (c *Client) PostJSON(ctx context.Context, action string, form map[string]string, out any) error {
	raw, err := c.post(ctx, action, form)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("解析服务端响应失败：%w", err)
	}
	return nil
}

// post 提交表单。首次可能撞上挑战页，此时解出 cookie 再重试。
func (c *Client) post(ctx context.Context, action string, form map[string]string) ([]byte, error) {
	c.mu.Lock()
	cached := c.cookie
	if c.cookie != "" && time.Since(c.cookieAt) > cookieLifetime {
		cached = ""
		c.cookie = ""
	}
	c.mu.Unlock()

	raw, err := c.postRaw(ctx, action, form, cached)
	if err != nil {
		return nil, err
	}
	if !isChallenge(string(raw)) {
		return raw, nil
	}

	solved := solveChallenge(string(raw))
	if solved == "" {
		return nil, fmt.Errorf("服务端挑战解析失败")
	}
	c.mu.Lock()
	c.cookie = solved
	c.cookieAt = time.Now()
	c.mu.Unlock()

	raw, err = c.postRaw(ctx, action, form, solved)
	if err != nil {
		return nil, err
	}
	if isChallenge(string(raw)) {
		return nil, fmt.Errorf("服务端挑战未通过")
	}
	return raw, nil
}

func (c *Client) postRaw(ctx context.Context, action string, form map[string]string, cookie string) ([]byte, error) {
	body := url.Values{}
	for k, v := range form {
		body.Set(k, v)
	}
	req, err := http.NewRequestWithContext(
		ctx, http.MethodPost, BaseURL+"/api/index.php?action="+action,
		strings.NewReader(body.Encode()),
	)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-PCL3-Key", clientKey())
	req.Header.Set("User-Agent", "SLATCL-Go/1.0")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: "__test", Value: cookie})
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
}

// ------------------------------------------------------------------
//  反馈
// ------------------------------------------------------------------

// FeedbackResult 是反馈提交结果。
type FeedbackResult struct {
	OK       bool `json:"ok"`
	Feedback struct {
		ID string `json:"id"`
	} `json:"feedback"`
	Mailed bool   `json:"mailed"`
	Msg    string `json:"msg,omitempty"`
}

// SubmitFeedback 提交一条反馈。
func (c *Client) SubmitFeedback(ctx context.Context, title, content, category, qq, contact, version, system, log string) (*FeedbackResult, error) {
	form := map[string]string{
		"title":    title,
		"content":  content,
		"category": category,
		"qq":       qq,
		"contact":  contact,
		"version":  version,
		"system":   system,
		"log":      log,
	}
	var out FeedbackResult
	if err := c.PostJSON(ctx, "feedback", form, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// TrackResult 是提交进度查询结果。
type TrackResult struct {
	OK   bool   `json:"ok"`
	Type string `json:"type"`
	Item struct {
		ID      string  `json:"id"`
		Title   string  `json:"title"`
		Status  string  `json:"status"`
		Reply   string  `json:"reply"`
		Time    flexInt `json:"time"`
		Updated flexInt `json:"updated"`
	} `json:"item"`
}

// Track 查询一条反馈的处理进度。
func (c *Client) Track(ctx context.Context, id string) (*TrackResult, error) {
	var out TrackResult
	if err := c.GetJSON(ctx, "track", map[string]string{"id": id}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ------------------------------------------------------------------
//  新功能投票
// ------------------------------------------------------------------

// Idea 是一条新功能建议。
type Idea struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Desc     string  `json:"desc"`
	Category string  `json:"category"`
	Votes    int     `json:"votes"`
	Time     flexInt `json:"time"`
}

// VoteListResult 是投票列表。
type VoteListResult struct {
	OK    bool   `json:"ok"`
	Ideas []Idea `json:"ideas"`
	Total int    `json:"total"`
}

// VoteList 拉取新功能投票列表。
func (c *Client) VoteList(ctx context.Context) (*VoteListResult, error) {
	var out VoteListResult
	if err := c.GetJSON(ctx, "vote_list", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// VoteSubmitResult 是投票提交结果。
type VoteSubmitResult struct {
	OK   bool `json:"ok"`
	Idea struct {
		ID string `json:"id"`
	} `json:"idea"`
}

// SubmitVote 提交一条新功能建议。
func (c *Client) SubmitVote(ctx context.Context, title, desc, category, qq string) (*VoteSubmitResult, error) {
	form := map[string]string{
		"title":    title,
		"desc":     desc,
		"category": category,
		"qq":       qq,
	}
	var out VoteSubmitResult
	if err := c.PostJSON(ctx, "vote_submit", form, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ------------------------------------------------------------------
//  回声洞
// ------------------------------------------------------------------

// Cave 是一条回声洞留言。
type Cave struct {
	ID     string  `json:"id"`
	Text   string  `json:"text"`
	Author string  `json:"author"`
	QQ     string  `json:"qq"`
	Time   flexInt `json:"time"`
}

// CaveResult 是随机留言结果。
type CaveResult struct {
	OK   bool  `json:"ok"`
	Cave *Cave `json:"cave"`
}

// RandomCave 随机取一条回声洞留言。
func (c *Client) RandomCave(ctx context.Context) (*CaveResult, error) {
	var out CaveResult
	if err := c.GetJSON(ctx, "cave", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CaveSubmitResult 是留言提交结果。
type CaveSubmitResult struct {
	OK   bool `json:"ok"`
	Cave struct {
		ID string `json:"id"`
	} `json:"cave"`
	Mailed bool `json:"mailed"`
}

// SubmitCave 提交一条回声洞留言。
func (c *Client) SubmitCave(ctx context.Context, text, author, qq string) (*CaveSubmitResult, error) {
	form := map[string]string{"text": text, "author": author, "qq": qq}
	var out CaveSubmitResult
	if err := c.PostJSON(ctx, "cave_submit", form, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
