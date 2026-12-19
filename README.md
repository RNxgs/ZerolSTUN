# ZerolSTUN

ZerolSTUN 是 ZerolSTUN 内核的 Windows 图形界面（Wails v3 + Go 后端 + React 前端），给没有公网 IP 的宽带一键开一个公网端口：朋友输入域名或公网地址即可连进你的游戏或服务。

> **开源说明**：本仓库开源的是 **ZerolSTUN 图形界面源码**；**ZerolSTUN 内核为独立闭源组件**，仅以可执行文件随发行包分发，源代码不在本仓库中。

## 界面预览

| 运行中（浅色） | 运行中（深色） |
| --- | --- |
| ![运行中（浅色）](gui/screenshots/running-light.png) | ![运行中（深色）](gui/screenshots/running-dark.png) |
| 空闲与配置 | NAT 类型检测 |
| ![空闲与配置](gui/screenshots/idle-light.png) | ![NAT 类型检测](gui/screenshots/nat-dark.png) |

> 截图使用程序内置演示数据，仅用于展示界面；实际显示内容取决于本机配置与映射状态。

## 主要功能

- **打洞与转发**：原生 TCP/UDP 端口映射与转发，支持多端口（最多 8 个）
- **UPnP / STUN**：自动发现路由器并添加/续期/删除映射，失败回退纯 STUN
- **已连接 IP**：玩家列表、延迟曲线（TCP RTT 采样）、断开/拉黑（临时或永久）
- **NAT 类型检测**、端口探测提示
- **开服通知**：QQ/163/126 邮箱、PushPlus、企业微信/钉钉/飞书 Webhook、Telegram
- **域名与 SRV 自动维护**：Cloudflare API 自动创建/更新 SRV 记录，预设支持 Minecraft Java（默认 `_minecraft._tcp` 25565）、TeamSpeak 3、Mumble、SIP、XMPP，也可自定义
- **安全**：配置中的授权码 / Webhook / Token 以 Windows DPAPI 当前用户密文保存，界面中明文显示；主程序、内核与安装包带 Authenticode 签名；GUI 启动内核前校验内核 SHA256

## 下载与使用

- 发行包与安装包见 [Releases](../../releases)。
- 使用步骤见 [gui/README.md](gui/README.md) 与 [gui/使用说明.md](gui/使用说明.md)。

## 目录结构

```text
ZerolSTUN
├─ README.md
├─ LICENSE                    图形界面源码的 GPL-3.0 许可证文本
└─ gui/
   ├─ README.md / 使用说明.md
   ├─ 图标素材/
   ├─ ZerolSTUNData/          离线 IP 库与第三方许可
   └─ 开发/
      ├─ wails/               图形界面源码（Go + React，独立 Go 模块）
      └─ installer/           NSIS 安装包脚本
```

内核可执行文件 `core\zerolstun.exe` 不在源码仓库中；请从 Releases 发行包获取（闭源二进制）。

## 从源码构建 GUI

需要 Windows、Go（加入 PATH）、Node.js/npm、Wails v3 CLI（`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`）；制作安装包还需要 NSIS（`makensis` 加入 PATH）。

1. 从 Releases 的便携包中取出 `core\zerolstun.exe`，放到仓库根部 `core\zerolstun.exe`。
2. 运行 `gui\开发\wails\build.ps1`：构建前端与 Wails 主程序，将内核 SHA256 注入 GUI 的完整性校验，输出 `gui\dist\ZerolSTUN-v<版本>-win64.zip`（如果本机存在对应的代码签名证书会自动签名，否则跳过签名）。
3. 可选：运行 `gui\开发\installer\build-installer.ps1` 生成 NSIS 安装包。

## 许可

- ZerolSTUN 图形界面源码：GNU GPL v3 或更高版本（GPL-3.0-or-later），见 [LICENSE](LICENSE)。
- ZerolSTUN 内核：闭源组件，仅以二进制随发行包分发，不公开源代码，不在开源许可范围内。
- 第三方组件许可：见 [gui/ZerolSTUNData/第三方组件与许可.txt](gui/ZerolSTUNData/第三方组件与许可.txt)。
