# ZerolSTUN Linux GUI 源码

只用于 Linux 的一套 GUI 源码；Windows 那套在 `源码\Windows\`，两边不共用文件。

## 目录

- `gui\`：Go 模块 `zerolstun_gui`；平台实现 `internal\core\open_other.go`、`internal\engine\kill_other.go`、`internal\engine\nettable_linux.go`、`internal\diagnostics\netdiag_other.go`、`internal\secret\protect_other.go` 等（只保留 Linux 需要的文件），`frontend\` 为 React/Vite 源码。
- `build-linux.sh`：Linux 构建入口（在仓库根执行）。默认 cgo 构建（Wails v3 + GTK4 + WebKitGTK 6.0）；也可设 `ZEROLSTUN_PUREGO=1` 用 purego 后端（不需要 gcc 和 `-dev` 头文件，运行仍需要系统 GTK4/WebKitGTK 6.0 运行库）。

## 构建

需要 Go 1.27+、Node/npm（缺 `node_modules` 时脚本会 `npm ci`）。默认 cgo 构建还需要 `gcc`、`pkg-config`、`libgtk-4-dev`、`libwebkitgtk-6.0-dev`；purego 构建不需要这些开发包。

Linux 内核为独立闭源组件，不在本仓库源码中。先准备内核二进制（二选一）：

- 从 Releases 的 Linux 包解压，把 `core/zerolstun` 放到仓库根 `core/zerolstun`；
- 或设置环境变量 `ZEROLSTUN_KERNEL_BIN=/路径/zerolstun`。

然后在仓库根执行：

```bash
ZEROLSTUN_PUREGO=1 bash 源码/Linux/build-linux.sh
# 或 cgo 构建（去掉 ZEROLSTUN_PUREGO=1）
# 已有 frontend/dist 且不想改前端时可加 ZEROLSTUN_SKIP_FRONTEND=1
```

输出：`gui/dist/ZerolSTUN-v4.6.0-linux-x86_64/`、`gui/dist/ZerolSTUN-v4.6.0-linux-x86_64.tar.gz`、`.sha256`。构建脚本会把内核二进制的 SHA256 注入 GUI 的完整性校验，并附带 `gui\README.md`、`gui\使用说明.md`、`gui\ZerolSTUNData\` 与 `stun_servers.txt`。Linux 上界面默认在带 Xwayland 的 Wayland 会话中设 `GDK_BACKEND=x11`（可用环境变量覆盖）；凭证使用 `~/.config/zerolstun/secret.key`（0600）做 AES-256-GCM。

## 测试

```bash
cd 源码/Linux/gui
CGO_ENABLED=0 go test -tags purego ./...
```

在 Linux 实际运行需要 GTK4 / WebKitGTK 6.0 / libsoup 3 运行库；运行注意（防火墙实际 `bind_port` 放行、SSDP 单播中继、SRV 目标域名解析）见 `gui/README.md` 与 `gui/使用说明.md`。
