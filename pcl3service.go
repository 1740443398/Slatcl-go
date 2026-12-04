// 自有服务端接入层：更新检查、公告、联机配置、赞助名单、连通性探测。
// 所有错误收进结构返回，前端永远拿到可渲染的数据。
package main

import (
	"context"

	"slatcl-go/internal/pcl3api"
)

// Pcl3Service 对接 SLATCL 自有服务端。
type Pcl3Service struct{}

// Pcl3Status 是连通性探测结果。
type Pcl3Status struct {
	OK     bool   `json:"ok"`
	Online bool   `json:"online"`
	Error  string `json:"error,omitempty"`
	URL    string `json:"url"`
}

// Status 探测服务端是否可达。
func (s *Pcl3Service) Status() Pcl3Status {
	online, err := pcl3api.New().Status(context.Background())
	r := Pcl3Status{OK: err == nil, Online: online, URL: pcl3api.BaseURL}
	if err != nil {
		r.Error = err.Error()
	}
	return r
}

// Check 查询更新与公告。
func (s *Pcl3Service) Check(version string, channel string) *pcl3api.CheckResult {
	r, err := pcl3api.New().Check(context.Background(), version, channel)
	if err != nil {
		return &pcl3api.CheckResult{}
	}
	return r
}

// LinkConfig 查询联机组件配置。
func (s *Pcl3Service) LinkConfig() *pcl3api.LinkConfigResult {
	r, err := pcl3api.New().LinkConfig(context.Background())
	if err != nil {
		return &pcl3api.LinkConfigResult{}
	}
	return r
}

// Donors 查询赞助名单。
func (s *Pcl3Service) Donors() *pcl3api.DonorsResult {
	r, err := pcl3api.New().Donors(context.Background())
	if err != nil {
		return &pcl3api.DonorsResult{}
	}
	return r
}
