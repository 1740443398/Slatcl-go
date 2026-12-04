// motdcheck：命令行冒烟工具，直接调用 motd 包验证协议实现。
// 用法：go run ./cmd/motdcheck <服务器地址> [auto|java|bedrock]
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"slatcl-go/internal/motd"
)

func main() {
	addr := "mc.hypixel.net"
	kind := "auto"
	if len(os.Args) > 1 {
		addr = os.Args[1]
	}
	if len(os.Args) > 2 {
		kind = os.Args[2]
	}
	r := motd.Query(addr, kind)
	// favicon 太长，冒烟输出里截掉
	r.Favicon = ""
	out, _ := json.MarshalIndent(r, "", "  ")
	fmt.Println(string(out))
}
