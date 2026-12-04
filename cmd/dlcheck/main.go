// 安装器自检：manifest -> 安装 -> 打印结果。
// 用法：go run ./cmd/dlcheck <游戏目录> <版本id> [--assets=0]
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"slatcl-go/internal/download"
	"slatcl-go/internal/minecraft"
)

func main() {
	assets := flag.Int("assets", 0, "限制资源文件数量，0 表示全部")
	flag.Parse()
	args := flag.Args()
	if len(args) < 2 {
		fmt.Println("用法：dlcheck <游戏目录> <版本id>")
		os.Exit(2)
	}
	dir, id := args[0], args[1]

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	t0 := time.Now()
	last := time.Time{}
	err := download.Install(ctx, download.Options{
		GameDir: dir, ID: id, Mirror: true, Threads: 16, MaxAssets: *assets,
	}, func(p download.Progress) {
		if time.Since(last) < time.Second && p.Stage != "done" && p.Stage != "error" {
			return
		}
		last = time.Now()
		fmt.Printf("[%6.1fs] %-10s %d/%d  %.1f/%.1f MB  %.1f MB/s  %s\n",
			time.Since(t0).Seconds(), p.Stage, p.Done, p.Total,
			float64(p.Bytes)/(1<<20), float64(p.TotalBytes)/(1<<20),
			float64(p.Speed)/(1<<20), p.File)
	})
	if err != nil {
		fmt.Println("失败：", err)
		os.Exit(1)
	}

	fmt.Println("安装完成，版本扫描结果：")
	for _, m := range minecraft.ScanVersions(dir) {
		fmt.Printf("  %-16s %-8s java=%d loader=%s release=%s\n", m.ID, m.Type, m.JavaMajor, m.Loader, m.ReleaseTime)
	}

	p, err := minecraft.Prepare(minecraft.LaunchOptions{
		GameDir: dir, VersionID: id, JavaPath: "java.exe", PlayerName: "Test",
	})
	if err == nil {
		fmt.Printf("类路径 %d 项，参数 %d 个，警告 %v\n", p.ClasspathCount, len(p.Args), p.Warnings)
	}
}
