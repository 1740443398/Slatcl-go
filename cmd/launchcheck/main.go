// launchcheck 是启动链路的命令行冒烟工具：
// 扫描目录 → 选版本 → 拼命令 → 打印结果，不真的启动进程。
//
// 用法：launchcheck <游戏目录> [版本 id]
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"slatcl-go/internal/minecraft"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("用法：launchcheck <游戏目录> [版本 id]")
		os.Exit(2)
	}
	dir := os.Args[1]

	fmt.Println("== 探测到的游戏目录 ==")
	for _, d := range minecraft.Discover() {
		fmt.Printf("  %-46s %-12s %d 个版本\n", d.Path, d.Label, d.Versions)
	}

	versions := minecraft.ScanVersions(dir)
	fmt.Printf("\n== %s 下的版本（%d）==\n", dir, len(versions))
	for _, v := range versions {
		note := ""
		if v.Loader != "" {
			note += " [" + v.Loader + "]"
		}
		if v.Broken {
			note += " [损坏:" + v.BrokenWhy + "]"
		}
		fmt.Printf("  %-28s %-10s java%d%s\n", v.ID, v.Type, v.JavaMajor, note)
	}

	target := ""
	if len(os.Args) >= 3 {
		target = os.Args[2]
	} else if len(versions) > 0 {
		target = versions[0].ID
	}
	if target == "" {
		fmt.Println("\n没有可启动的版本")
		return
	}

	fmt.Println("\n== 本机 Java ==")
	javas := minecraft.FindJavas()
	for _, j := range javas {
		fmt.Printf("  Java %-3d %-2s位 %-22s %s\n", j.Major, j.Arch, j.Vendor, j.Path)
	}
	if len(javas) == 0 {
		fmt.Println("  没找到任何 Java")
	}

	javaPath := ""
	need := 8
	for _, v := range versions {
		if v.ID == target && v.JavaMajor > 0 {
			need = v.JavaMajor
		}
	}
	if j := minecraft.PickJava(javas, need); j != nil {
		javaPath = j.Path
	}
	if javaPath == "" && len(javas) > 0 {
		javaPath = javas[0].Path
	}

	fmt.Printf("\n== 拼装 %s 的启动命令 ==\n", target)
	p, err := minecraft.Prepare(minecraft.LaunchOptions{
		GameDir:    dir,
		VersionID:  target,
		JavaPath:   javaPath,
		PlayerName: "Tester",
		MemoryMB:   4096,
		Width:      1280,
		Height:     720,
	})
	if err != nil {
		fmt.Println("拼装失败：", err)
		os.Exit(1)
	}

	fmt.Println("Java :", p.Exe)
	fmt.Println("工作目录:", p.Dir)
	fmt.Println("主类 :", p.MainClass)
	fmt.Println("类路径项:", p.ClasspathCount)
	fmt.Println("natives:", p.NativesDir)
	if len(p.Warnings) > 0 {
		fmt.Println("警告 :")
		for _, w := range p.Warnings {
			fmt.Println("  -", w)
		}
	}
	if len(p.Missing) > 0 {
		fmt.Printf("缺失库 %d 个，例如：\n", len(p.Missing))
		for i, m := range p.Missing {
			if i >= 5 {
				fmt.Println("  ...")
				break
			}
			fmt.Println("  -", m)
		}
	}
	fmt.Println("\n完整参数：")
	fmt.Println("  " + strings.Join(p.Args, "\n  "))
	fmt.Println("\n【未启动进程，仅验证拼装】")
	_ = filepath.Separator
}
