# ZerolSTUN

ZerolSTUN 是 ZerolSTUN 内核的图形界面（Wails v3 + Go 后端 + React 前端），给没有公网 IP 的宽带一键开一个公网端口：朋友输入域名或公网地址即可连进你的游戏或服务。现已支持 **Windows 与 Linux（x86_64）** 两个平台。

当前版本：`4.6.0`（2026-12-26 更新）

> **开源说明**：本仓库开源的是 **ZerolSTUN 图形界面源码**（GPL-3.0-or-later）；**ZerolSTUN 内核为独立闭源组件**，仅以可执行文件随发行包分发，内核源码不在本仓库。内核源码在私有仓库维护。

## 界面预览

| 运行中（浅色） | 运行中（深色） |
| --- | --- |
| ![运行中（浅色）](gui/screenshots/running-light.png) | ![运行中（深色）](gui/screenshots/running-dark.png) |
| 空闲与配置 | NAT 类型检测 |
| ![空闲与配置](gui/screenshots/idle-light.png) | ![NAT 类型检测](gui/screenshots/nat-dark.png) |

> 截图使用程序内置演示数据，仅用于展示界面；实际显示内容取决于本机配置与映射状态。

## 近期更新（2026-12-26）

- **新增 Linux 版**：与 Windows 同一内核能力（TCP/UDP 映射与转发、测试模式、UPnP、NAT 检测、玩家列表/延迟/拉黑、通知/站点状态推送、域名与 SRV 维护）；Linux 使用 GTK4 + WebKitGTK 6.0，在 GNOME Wayland + Xwayland 环境默认走 X11 后端，支持 `xdg-open`、`/proc/net/tcp` 玩家识别、`TCP_INFO` 延迟、按进程组结束内核。
- **Linux 运行要点**：凭证使用 `~/.config/zerolstun/secret.key`（0600）做 AES-256-GCM（与 Windows DPAPI 密文不互通）；防火墙按实际 `bind_port` 放行；路由器不响应 SSDP 组播时可用单播 M-SEARCH 中继，再不行回退纯 STUN。
- **修复 WAN 端口探测误报**：外部检查服务返回 `closed` 不再直接判成“未开放/被防火墙拦截”，改为 `unknown`（界面“未确认”）并提示 `wan_unverified`；路由器不支持 NAT 回环或检测服务不可用时，不再与真实外部连接结果矛盾。
- **修复端口未就绪重试**：`--retry=true` 时 TCP 目标端口未就绪会每 3 秒重探并更新日志，变为可连接即停止；`--retry=false` 只探测一次。STUN/打洞失败重试语义保留。
- **修复 UDP 实例 UPnP 事件的 `proto` 字段**（此前写死为 `tcp`，现为当前实例协议）。
- **域名核对增强**：开启自动维护 SRV 记录后，「核对」会同时检查主域名和 SRV 目标域名的 A 记录并显示状态；目标域名无法解析或与公网 IP 不一致时给出提示并写入日志。SRV 记录本身也需要目标域名有可解析的 A/AAAA/CNAME 记录。
- **文档与 CLI 帮助**更新：移除 `--mode test` / `--no-forward` 的“当前版本不支持”等过时说法；补充 Linux 防火墙、SSDP、SRV 目标解析、重试与“未确认”说明。
- **源码按平台彻底分开**：`源码/Windows/` 与 `源码/Linux/` 是两套独立源码（无共享文件/junction，各自只有本平台实现）；`源码/Windows/build.ps1` 与 `源码/Linux/build-linux.sh` 分别构建两个平台。
- **打包**：Windows 便携 zip 与 NSIS 安装包已重建并签名；新增 Linux x86_64 `.tar.gz` 正式版。完整变更见 [CHANGELOG.md](CHANGELOG.md)。

## 下载与使用

发行包与安装包见 [Releases](https://github.com/RNxgs/ZerolSTUN/releases)：

- **Windows**：`ZerolSTUN-v4.6.0-win64.zip`（便携版，解压后运行 `ZerolSTUN.exe`）或 `ZerolSTUN-Setup-v4.6.0-win64.exe`（NSIS 安装包）。
- **Linux**：`ZerolSTUN-v4.6.0-linux-x86_64.tar.gz`；解压后运行 `ZerolSTUN`（或 `./ZerolSTUN`），内核在同目录 `core/zerolstun`。需要系统已安装 GTK4、WebKitGTK 6.0 与 libsoup 3 运行库（Ubuntu 24.04+/26.04 等带 GNOME 桌面的发行版通常已具备）。
- 每个压缩包/安装包都附带 `.sha256` 校验文件。Windows 签名为自签名证书，未受系统默认信任；其他电脑可能提示「未知发布者」，请核对 SHA256。

使用说明见 [gui/README.md](gui/README.md) 与 [gui/使用说明.md](gui/使用说明.md)。Linux 注意事项见 [源码/Linux/README.md](源码/Linux/README.md)。

## 主要功能

- **打洞与转发**：原生 TCP/UDP 端口映射与转发，支持多端口（最多 8 个）
- **模式**：转发模式（socket 内置转发 / none 只打映射不转发）、测试模式（内置 `It works!` 服务）
- **UPnP / STUN**：自动发现路由器并添加/续期/删除映射，失败回退纯 STUN；NAT1–NAT4 行为检测
- **已连接 IP**：玩家列表、延迟曲线（TCP RTT 采样）、断开/拉黑（临时或永久）
- **开服通知**：QQ/163/126 邮箱、PushPlus、企业微信/钉钉/飞书 Webhook、Telegram
- **站点状态推送**：可选向自建 ZerolWeb 推送在线/离线/繁忙/维护/停服状态、在线人数与成员来源 IP；默认开启，推送地址、密钥文件与游戏推送标识仅保存在本地配置，不内置任何地址或密钥
- **域名与 SRV 自动维护**：Cloudflare API 自动创建/更新 SRV 记录，预设支持 Minecraft Java（`_minecraft._tcp` 25565）、TeamSpeak 3、Mumble、SIP、XMPP，也可自定义
- **安全**：配置中的授权码 / Webhook / Token 在 Windows 用 DPAPI 当前用户密文、在 Linux 用本机密钥文件 AES-256-GCM 保存（界面内明文显示）；Windows 主程序/内核/安装包带 Authenticode 自签名；GUI 启动内核前校验内核二进制 SHA256

## 目录结构

```text
ZerolSTUN
├─ README.md
├─ CHANGELOG.md
├─ LICENSE                      图形界面源码的 GPL-3.0 许可证文本
├─ gui/                         GUI 发布文档、图标素材、离线 IP 库与界面预览截图
└─ 源码/
   ├─ README.md
   ├─ Windows/
   │  ├─ gui/                    Windows GUI 源码（Go + React，独立 Go 模块）
   │  ├─ installer/              NSIS 安装包脚本
   │  └─ build.ps1               Windows GUI 构建脚本
   └─ Linux/
      ├─ gui/                    Linux GUI 源码（Go + React，独立 Go 模块）
      └─ build-linux.sh          Linux 构建脚本（仓库根执行）
```

> 内核源码不在本公开仓库中；本仓库的 `源码/` 只包含两套 GUI 源码。公开构建脚本会在没有内核源码时使用你从 Releases 取出的内核二进制完成构建。

## 从源码构建 GUI

需要 Go 1.27+、Node.js/npm（首次会 `npm ci`）；Windows 还需要 Wails v3 CLI（`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`）与 NSIS，Linux 默认需要 GTK4/WebKitGTK 6.0 开发包（或设置 `ZEROLSTUN_PUREGO=1` 走无需 cgo 的 purego 构建）。

**Windows**

1. 从 Releases 的 Windows 便携包取出 `core\zerolstun.exe`，放到仓库根 `core\zerolstun.exe`。
2. 在 PowerShell 运行 `powershell -NoProfile -ExecutionPolicy Bypass -File 源码\Windows\build.ps1`（构建前端 → 生成 syso → 构建 GUI → 用内核 SHA256 注入完整性校验 → 输出 `gui\dist\ZerolSTUN-v4.6.0-win64.zip`）。
3. 可选：`pwsh -NoProfile -File 源码\Windows\installer\build-installer.ps1` 生成 NSIS 安装包。

**Linux**（仓库根执行；把从 Linux 发行包取出的 `core/zerolstun` 放到仓库根 `core/zerolstun`，或设置 `ZEROLSTUN_KERNEL_BIN=/路径/zerolstun`）

```bash
ZEROLSTUN_PUREGO=1 bash 源码/Linux/build-linux.sh
```

如果不设置 `ZEROLSTUN_PUREGO`，需要 `gcc`、`pkg-config`、`libgtk-4-dev`、`libwebkitgtk-6.0-dev` 并走 cgo 构建。详细说明见 [源码/Linux/README.md](源码/Linux/README.md) 与 [源码/Windows/README.md](源码/Windows/README.md)；接口契约见 [开发/docs/interface.md](开发/docs/interface.md)。

## 许可

- ZerolSTUN 图形界面源码：GNU GPL v3 或更高版本（GPL-3.0-or-later），见 [LICENSE](LICENSE)。
- ZerolSTUN 内核：闭源组件，仅以二进制随发行包分发，不公开源代码，不在开源许可范围内。
- 第三方组件许可：见 [gui/ZerolSTUNData/第三方组件与许可.txt](gui/ZerolSTUNData/第三方组件与许可.txt)。
