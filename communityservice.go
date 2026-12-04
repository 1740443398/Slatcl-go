// 社区能力的服务层：反馈、新功能投票、回声洞。
// 对应 net 版的 ModFeedback.vb 与服务端 vote/cave 接口。
package main

import (
	"context"

	"slatcl-go/internal/pcl3api"
)

// CommunityService 封装社区类接口。
type CommunityService struct{}

// SubmitResult 是提交类接口的统一返回。
type SubmitResult struct {
	OK      bool   `json:"ok"`
	ID      string `json:"id"`
	Mailed  bool   `json:"mailed"`
	Message string `json:"message"`
}

// SubmitFeedback 提交反馈。
func (s *CommunityService) SubmitFeedback(title, content, category, qq, contact, version, system, log string) SubmitResult {
	r, err := pcl3api.New().SubmitFeedback(
		context.Background(), title, content, category, qq, contact, version, system, log,
	)
	if err != nil {
		return SubmitResult{OK: false, Message: err.Error()}
	}
	return SubmitResult{OK: r.OK, ID: r.Feedback.ID, Mailed: r.Mailed, Message: "反馈已提交"}
}

// Track 查询反馈处理进度。
func (s *CommunityService) Track(id string) *pcl3api.TrackResult {
	r, err := pcl3api.New().Track(context.Background(), id)
	if err != nil {
		return &pcl3api.TrackResult{}
	}
	return r
}

// VoteList 拉取新功能投票列表。
func (s *CommunityService) VoteList() *pcl3api.VoteListResult {
	r, err := pcl3api.New().VoteList(context.Background())
	if err != nil {
		return &pcl3api.VoteListResult{}
	}
	return r
}

// SubmitVote 提交新功能建议。
func (s *CommunityService) SubmitVote(title, desc, category, qq string) SubmitResult {
	r, err := pcl3api.New().SubmitVote(context.Background(), title, desc, category, qq)
	if err != nil {
		return SubmitResult{OK: false, Message: err.Error()}
	}
	return SubmitResult{OK: r.OK, ID: r.Idea.ID, Message: "建议已提交"}
}

// RandomCave 随机取一条回声洞留言。
func (s *CommunityService) RandomCave() *pcl3api.CaveResult {
	r, err := pcl3api.New().RandomCave(context.Background())
	if err != nil {
		return &pcl3api.CaveResult{}
	}
	return r
}

// SubmitCave 提交回声洞留言。
func (s *CommunityService) SubmitCave(text, author, qq string) SubmitResult {
	r, err := pcl3api.New().SubmitCave(context.Background(), text, author, qq)
	if err != nil {
		return SubmitResult{OK: false, Message: err.Error()}
	}
	return SubmitResult{OK: r.OK, ID: r.Cave.ID, Mailed: r.Mailed, Message: "留言已投稿"}
}
