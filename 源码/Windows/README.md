# ZerolSTUN Windows GUI 源码

只用于 Windows 的一套 GUI 源码；Linux 那套在 `源码\Linux\`，两边不共用文件。

## 目录

- `gui\`：Go 模块 `zerolstun_gui`；平台实现 `internal\core\open_windows.go`、`internal\core\proc_windows.go`、`internal\engine\kill_windows.go`、`internal\engine\nettable_windows.go`、`internal\engine\proc_windows.go`、`internal\diagnostics\netdiag_windows.go`、`internal\secret\protect_windows.go`、`internal\zerolstun\proc_windows.go`；`frontend\` 为 React/Vite 前端；`build\windows\` 为 Wails 图标/清单资源。
- `installer\`：NSIS 安装包脚本（`build-installer.ps1`、`installer.nsi`）。
- `build.ps1`：Windows 构建入口（UTF-8 with BOM，可按 PowerShell 5.1 运行）。

## 构建

需要 PATH 中有 Go 1.27+、Node/npm、wails3 CLI（`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`，默认从 `%USERPROFILE%\go\bin` 找）；打安装包还需要 `makensis` 在 PATH 中。签名使用当前用户证书库里 `O=ZerolOwO` 的代码签名证书（没有则跳过并警告）。

1. **准备内核二进制（闭源，不在本仓库源码中）**：从 Releases 的 Windows 便携包取出 `core\zerolstun.exe`，放到仓库根 `core\zerolstun.exe`。
2. 在仓库根运行 `powershell -NoProfile -ExecutionPolicy Bypass -File 源码\Windows\build.ps1`：
   - 构建前端（缺 `node_modules` 时先 `npm ci`）；
   - 生成 Wails syso 资源 → 构建并签名 GUI；
   - 计算 `core\zerolstun.exe` 的 SHA256 并注入 GUI 完整性校验（`-X zerolstun_gui/internal/config.ExpectedKernelSHA256=...`）；
   - 将 GUI 复制到 `gui\ZerolSTUN.exe` 与仓库根 `ZerolSTUN.exe`，内核复制到 `gui\core\zerolstun.exe`；
   - 组装便携目录与 `gui\dist\ZerolSTUN-v4.6.0-win64.zip`、`.sha256`。
   - 若提供者拥有完整内核源码（内部仓库），脚本在 `源码\Windows\kernel` 存在时会从中重编内核；公开仓库没有该目录，所以使用你放入的内核二进制。
3. 可选：`pwsh -NoProfile -File 源码\Windows\installer\build-installer.ps1` 生成并签名 `gui\dist\ZerolSTUN-Setup-v4.6.0-win64.exe`。

## 测试

```powershell
cd 源码\Windows\gui
go test ./...
```

（需要 Go 1.27+ 与可用的 Windows 编译环境。）
