#!/usr/bin/env bash
# SLATCL Go 版一键构建脚本。
#
# 关键点：
#   1. 必须带 -H windowsgui，否则双击 exe 会弹出黑色控制台窗口
#   2. 产物统一输出到 go项目工作地/finish/exe/slatcl-go.exe
#   3. 先构建前端静态资源，再交给 Go 打包
#   4. 服务端共享密钥从 secrets/client_key.txt 注入（该目录不进版本库）
#
# 用法：
#   ./build.sh            构建生产版
#   ./build.sh dev        开发版（不压缩、保留调试信息）
set -euo pipefail

PROJ_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
GO_BIN="/c/Tools/go/bin/go.exe"
[ -x "$GO_BIN" ] || GO_BIN="$(command -v go)"
OUT_EXE="E:/蕭遞/PCL3/go项目工作地/finish/exe/slatcl-go.exe"

MODE="${1:-prod}"

# ---- 服务端共享密钥：构建期注入，源码与仓库中不保留明文 ----
KEY_FILE="$PROJ_DIR/secrets/client_key.txt"
LDFLAGS_EXTRA=""
if [ -f "$KEY_FILE" ]; then
  KEY="$(tr -d '\r\n' < "$KEY_FILE" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
  if [ -n "$KEY" ]; then
    LDFLAGS_EXTRA="-X slatcl-go/internal/pcl3api.ClientAPIKey=$KEY"
    echo "==> 已从 secrets/client_key.txt 注入服务端密钥"
  fi
else
  echo "==> 未找到 secrets/client_key.txt：社区接口写操作将被服务端拒绝"
  echo "    如需启用，请创建该文件并写入密钥；该目录不会被提交到版本库"
fi

echo "==> 构建前端"
cd "$PROJ_DIR/frontend"
npm run build

echo "==> 构建 Go 可执行文件（-H windowsgui 抑制黑窗口）"
cd "$PROJ_DIR"

if [ "$MODE" = "dev" ]; then
  # 开发版：保留调试信息，便于定位问题
  "$GO_BIN" build -tags production -buildvcs=false \
    -ldflags "-H windowsgui $LDFLAGS_EXTRA" -o "$OUT_EXE" .
else
  # 生产版：裁剪符号与调试信息
  "$GO_BIN" build -tags production -trimpath -buildvcs=false \
    -ldflags "-w -s -H windowsgui $LDFLAGS_EXTRA" -o "$OUT_EXE" .
fi

echo "==> 完成：$OUT_EXE"
ls -lh "$OUT_EXE"
