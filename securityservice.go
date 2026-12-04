// 安全服务：暴露 Minecraft2Shell 漏洞判定与资源包字体扫描给前端。
package main

import "slatcl-go/internal/security"

// SecurityService 提供启动器侧的安全检查。
type SecurityService struct{}

// CheckVersion 判断某个游戏版本是否受 Minecraft2Shell 影响。
func (s *SecurityService) CheckVersion(version string) security.VersionRisk {
	return security.CheckVersion(version)
}

// ScanPacks 扫描游戏目录资源包里的 TrueType 字体。
func (s *SecurityService) ScanPacks(gameDir string) []security.FontFinding {
	found, err := security.ScanResourcePacks(gameDir)
	if err != nil {
		return []security.FontFinding{}
	}
	return found
}
