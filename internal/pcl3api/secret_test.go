package pcl3api

import (
	"os"
	"regexp"
	"testing"
)

// TestClientKeyEnvOverride 确认环境变量优先级最高。
func TestClientKeyEnvOverride(t *testing.T) {
	t.Setenv(envClientKey, "from-env")
	old := ClientAPIKey
	ClientAPIKey = "from-build"
	defer func() { ClientAPIKey = old }()

	if got := clientKey(); got != "from-env" {
		t.Fatalf("环境变量应优先，得到 %q", got)
	}
}

// TestClientKeyBuildFallback 确认没有环境变量时回退到构建期注入值。
func TestClientKeyBuildFallback(t *testing.T) {
	t.Setenv(envClientKey, "")
	old := ClientAPIKey
	ClientAPIKey = "from-build"
	defer func() { ClientAPIKey = old }()

	if got := clientKey(); got != "from-build" {
		t.Fatalf("应回退到构建期注入值，得到 %q", got)
	}
}

// TestClientKeyEmpty 确认三者都没有时返回空串（不 panic）。
func TestClientKeyEmpty(t *testing.T) {
	t.Setenv(envClientKey, "")
	old := ClientAPIKey
	ClientAPIKey = ""
	defer func() { ClientAPIKey = old }()

	// 工作目录通常没有 secrets/client_key.txt；无论有没有都不应 panic
	_ = clientKey()
}

// longHex 匹配 48 位以上的连续十六进制串，即服务端密钥的典型形态。
var longHex = regexp.MustCompile(`(?i)\b[0-9a-f]{48,}\b`)

// TestSourceHasNoHardcodedKey 确认源码里不残留任何长 hex 明文密钥。
//
// 用正则探测而不是写死具体密钥值——写死等于换个地方再泄漏一次。
func TestSourceHasNoHardcodedKey(t *testing.T) {
	for _, name := range []string{"client.go", "community.go"} {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if loc := longHex.FindIndex(raw); loc != nil {
			t.Fatalf("%s 中残留疑似明文密钥，位置 %d", name, loc[0])
		}
	}
}

// TestClientKeyDefaultEmpty 确认构建期变量默认为空，必须由外部注入。
func TestClientKeyDefaultEmpty(t *testing.T) {
	if ClientAPIKey != "" {
		t.Fatal("ClientAPIKey 默认值应为空，由构建期或环境变量注入")
	}
}
