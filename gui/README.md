# ZerolSTUN · 内网端口打洞

给没有公网 IP 的宽带开一个公网端口：朋友输入一个 `IP:端口` 就能连进你的游戏或服务。

本程序是 ZerolSTUN 内核的图形界面（**Wails v3 + Go 后端 + React 前端**），不需要安装 Python 或 Electron。

- 程序版本：**4.5.2**
- 内置内核：**ZerolSTUN 1.0.2**（`core\zerolstun.exe`，主程序自动查找）

---

## 三步上手

1. 双击程序目录里的 **`ZerolSTUN.exe`**。
2. 「游戏预设」里选游戏，或选「自定义」手动填目标 IP（默认 `127.0.0.1` 本机）和端口。
3. 点「启动打洞」，等日志出现 `tcp://内网地址 <--ZerolSTUN--> tcp://公网地址`，把公网地址发给朋友。

点「停止」结束；正常 1～2 秒内会删除 UPnP 映射并释放端口。

窗口为无边框样式：拖动顶部标题栏移动，双击标题栏最大化/还原；右上角是自绘的最小化、最大化、关闭按钮；月亮/太阳图标切换浅色/深色主题。

## 功能

- **打洞与转发**：ZerolSTUN 原生 TCP/UDP 端口映射与转发，支持多端口（如瓦尔海姆 `2456,2457`、方舟 `7777,7778,27015`，最多 8 个）；
- **模式**：转发模式（socket 内置转发 / none 只打映射不转发）、测试模式（内置 `It works!` TCP/UDP 服务）；
- **UPnP**：可选自动发现路由器并添加/续期/退出删除映射，失败时回退纯 STUN；
- **已连接 IP**：玩家列表、延迟曲线（TCP 内核 RTT 采样，约 3 秒一次）、断开/拉黑（临时或永久）；
- **NAT 类型检测**：调用 `zerolstun natprobe --json`，多台 STUN 交叉验证 NAT1–NAT4；
- **端口探测提示**：内网/公网端口可连接性、目标端口未开与防火墙提示；
- **开服通知**：QQ/163/126 邮箱、PushPlus、企业微信/钉钉/飞书 Webhook、Telegram；
- **域名**：在「高级选项」填自己的域名，复制/通知使用 `域名:端口` 并核对解析；
- **SRV 自动维护**：在「高级选项」开启后，映射成功时通过 Cloudflare API 自动创建/更新 `服务.协议.SRV域名` 的 SRV 记录（服务名默认 `_minecraft`；内置预设：Minecraft Java `_minecraft._tcp` 25565、TeamSpeak 3 `_ts3._udp` 9987、Mumble `_mumble._tcp` 64738、SIP `_sip._udp` 5060、XMPP `_xmpp-client._tcp` 5222，也可自定义；目标为 SRV 域名本身，端口为当前公网端口）；「SRV 域名」可单独填写（如 `MC.Example.com`，留空则用上面的域名）；需填 Cloudflare API Token（权限 `Zone:Read` + `DNS:Edit`）和本地端口（默认 `25565`，只处理目标端口等于它的那一路映射，协议需与上方 UDP 开关一致）；停止程序不会删除 SRV 记录；
- **诊断包**：导出脱敏配置、网络信息与最近日志；
- **代码签名与内核完整性校验**：发布的主程序、安装包与内核 exe 均带 Authenticode 签名（当前为自签名证书 `CN=初柊, O=ZerolOwO`，其他电脑需导入并信任该证书才不提示未知发布者）；GUI 启动内核前会校验 `core\zerolstun.exe` 的 SHA256 与构建时预期值，不一致（被替换或版本不匹配）时拒绝启动。

## 硬性前提

- 运营商给的是 NAT1（全锥型）；对称型 NAT（NAT4）打不了洞，这是协议限制；
- 路由器 UPnP 或 DMZ 至少开一个（关闭时通常只能靠纯 STUN 且可能被过滤）；
- 系统防火墙放行对应端口（UDP 游戏还要放行 UDP）。

## 文件说明

| 文件/目录 | 说明 |
|---|---|
| `ZerolSTUN.exe` | 主程序（Wails v3） |
| `core\zerolstun.exe` | ZerolSTUN 内核（1.0.2），主程序自动查找（旧版同目录 `zerolstun.exe` 仍兼容） |
| `zerolstun_config.jsonc` | 配置文件（含口令请勿外发；旧版配置文件/数据目录首次启动自动迁移） |
| `blacklist.json` | 黑名单 |
| `ZerolSTUNData/` | 数据目录：ip2region 离线库、邮件头像、许可证 |
| `logs/` | 运行日志与崩溃日志 |
| `使用说明.md` | 详细使用说明 |
| `开发/wails/` | Wails v3 源码工程（`build.ps1` 可一键重建可执行程序并打包到 `dist/`） |

## 许可与出处

ZerolSTUN 图形界面源码按 **GPL-3.0-or-later** 开源分发，不提供任何担保。
ZerolSTUN 内核为独立闭源组件（仅以可执行文件随程序分发，不公开源代码）。
许可证全文见 `ZerolSTUNData/GPL-3.0.txt`，第三方组件说明见 `ZerolSTUNData/第三方组件与许可.txt`。

## 安全提示

打洞之后端口在公网上，扫到的人都能连，能否进入由你的游戏或服务决定——不要把 RDP、SMB、无密码后台暴露出去。
配置里的邮箱授权码、Webhook token 与 Cloudflare API Token 等凭证在 `zerolstun_config.jsonc` 中以密文保存（`enc:v1:`，Windows DPAPI 当前用户作用域加密，界面中仍明文显示/填写）；换电脑、换 Windows 用户或重装系统后需要重新填写这些凭证。该文件仍请勿外发（其中还有邮箱、域名等普通信息；排错请用「导出诊断包」，已脱敏）。建议 Cloudflare API Token 只授予 `Zone:Read` + `DNS:Edit` 并限制到自己的域名 Zone。
