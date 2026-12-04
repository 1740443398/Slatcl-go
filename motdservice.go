// MOTD 查询服务：暴露给前端唯一入口。错误一律收进 Result，
// 前端永远拿到的都是可渲染的结构。
package main

import (
	"slatcl-go/internal/motd"
)

// MotdService 服务器状态查询服务。
type MotdService struct{}

// Query 查询服务器 MOTD / 延迟 / 在线人数 / 玩家名单 / DNS 记录。
// kind 取值 auto / java / bedrock。
func (s *MotdService) Query(input string, kind string) *motd.Result {
	return motd.Query(input, kind)
}
