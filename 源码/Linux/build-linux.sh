#!/usr/bin/env bash
# ZerolSTUN Linux 独立源码构建脚本（在 源码/Linux 目录下、Linux 上原生构建）
# 内核 CGO_ENABLED=0；GUI 默认 cgo + GTK4/WebKitGTK 6.0，或设 ZEROLSTUN_PUREGO=1 用无需 cgo 的 purego 后端。
# 依赖：Go（内核要求 >= go.mod 的 1.27）、gcc、pkg-config、libgtk-4-dev、libwebkitgtk-6.0-dev；
#       前端构建需 Node/npm（若已有 frontend/dist，可设 ZEROLSTUN_SKIP_FRONTEND=1 跳过）。
# 输出：gui/dist/ZerolSTUN-v<版本>-linux-<架构>/ 与同名 .tar.gz / .sha256
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
GUI_SRC="$SCRIPT_DIR/gui"
KERNEL_SRC="$SCRIPT_DIR/kernel"
SOURCE_ROOT="$(dirname "$SCRIPT_DIR")"
REPO_ROOT="$(dirname "$SOURCE_ROOT")"
GUI_ROOT="$REPO_ROOT/gui"
DIST_ROOT="$GUI_ROOT/dist"
VER="$(sed -n 's/^const AppVersion = "\(.*\)"$/\1/p' "$GUI_SRC/internal/config/config.go" | head -n 1)"
[ -n "$VER" ] || { echo "[build-linux] 无法读取 GUI 版本号" >&2; exit 1; }
ARCH="$(uname -m)"
STAGE="$DIST_ROOT/ZerolSTUN-v$VER-linux-$ARCH"
PUREGO="${ZEROLSTUN_PUREGO:-0}"

log() { printf '[build-linux] %s\n' "$*"; }
die() { printf '[build-linux] 错误：%s\n' "$*" >&2; exit 1; }

[ "$(uname -s)" = "Linux" ] || die "此脚本只能在 Linux 上原生构建 GUI"
command -v go >/dev/null 2>&1 || die "找不到 go，请安装 Go 1.27 或更高版本"
if [ "$PUREGO" = "1" ]; then
  log "使用 Wails purego 后端（CGO_ENABLED=0，不需要 gcc 与 -dev 开发包；运行仍需系统有 GTK4/WebKitGTK 6.0）"
else
  command -v gcc >/dev/null 2>&1 || die "找不到 gcc，请安装 gcc（build-essential）"
  command -v pkg-config >/dev/null 2>&1 || die "找不到 pkg-config"
  pkg-config --exists gtk4 webkitgtk-6.0 || die "缺少 GTK4 / WebKitGTK 6.0 开发包（Ubuntu/Debian：sudo apt install gcc pkg-config libgtk-4-dev libwebkitgtk-6.0-dev）；或设 ZEROLSTUN_PUREGO=1 用无需 cgo 的 purego 后端"
fi

if [ "${ZEROLSTUN_SKIP_FRONTEND:-0}" != "1" ]; then
  command -v npm >/dev/null 2>&1 || die "找不到 npm；已有 frontend/dist 时可设 ZEROLSTUN_SKIP_FRONTEND=1 跳过前端构建"
  ( cd "$GUI_SRC/frontend"
    if [ ! -d node_modules ]; then npm ci; fi
    npm run build )
fi
[ -f "$GUI_SRC/frontend/dist/index.html" ] || die "缺少 frontend/dist/index.html（请先构建前端）"

rm -rf "$STAGE"
mkdir -p "$STAGE/core" "$STAGE/ZerolSTUNData"

log "准备内核（Linux 内核为闭源组件，公开仓库不含 kernel 源码）"
if [ -f "$KERNEL_SRC/go.mod" ]; then
  ( cd "$KERNEL_SRC"
    CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "$STAGE/core/zerolstun" ./cmd/zerolstun )
else
  KERNEL_BIN="${ZEROLSTUN_KERNEL_BIN:-$REPO_ROOT/core/zerolstun}"
  [ -f "$KERNEL_BIN" ] || die "缺少 Linux 内核二进制：请从 Releases 的 Linux 包取出 core/zerolstun 并放到仓库根 core/zerolstun，或设 ZEROLSTUN_KERNEL_BIN=/路径/zerolstun"
  cp "$KERNEL_BIN" "$STAGE/core/zerolstun"
fi
chmod +x "$STAGE/core/zerolstun"
KERNEL_HASH="$(sha256sum "$STAGE/core/zerolstun" | awk '{print toupper($1)}')"

log "构建图形界面（Wails v3，GTK4 + WebKitGTK 6.0）"
if [ "$PUREGO" = "1" ]; then
  log "GUI 构建方式：purego（CGO_ENABLED=0）"
  ( cd "$GUI_SRC"
    CGO_ENABLED=0 go build -tags "purego production" -trimpath -buildvcs=false \
      -ldflags "-s -w -X zerolstun_gui/internal/config.ExpectedKernelSHA256=$KERNEL_HASH" \
      -o "$STAGE/ZerolSTUN" . )
else
  ( cd "$GUI_SRC"
    CGO_ENABLED=1 go build -tags production -trimpath -buildvcs=false \
      -ldflags "-s -w -X zerolstun_gui/internal/config.ExpectedKernelSHA256=$KERNEL_HASH" \
      -o "$STAGE/ZerolSTUN" . )
fi
chmod +x "$STAGE/ZerolSTUN"

cp "$GUI_ROOT/README.md" "$GUI_ROOT/使用说明.md" "$STAGE/"
cp "$REPO_ROOT/stun_servers.txt" "$STAGE/"
cp -a "$GUI_ROOT/ZerolSTUNData/." "$STAGE/ZerolSTUNData/"
# 运行产物不入发布包
rm -f "$STAGE/ZerolSTUNData/brand_icon.png"
find "$STAGE" -name '*.log' -delete

( cd "$DIST_ROOT" && tar -czf "ZerolSTUN-v$VER-linux-$ARCH.tar.gz" "ZerolSTUN-v$VER-linux-$ARCH" )
( cd "$DIST_ROOT" && sha256sum "ZerolSTUN-v$VER-linux-$ARCH.tar.gz" > "ZerolSTUN-v$VER-linux-$ARCH.tar.gz.sha256" )
log "输出目录：$STAGE"
log "压缩包：$DIST_ROOT/ZerolSTUN-v$VER-linux-$ARCH.tar.gz"
