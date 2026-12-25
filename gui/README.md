# ZerolSTUN · 内网端口打洞

给没有公网 IP 的宽带开一个公网端口：朋友输入一个 `IP:端口` 就能连进你的游戏或服务。

本程序是 ZerolSTUN 内核的图形界面（**Wails v3 + Go 后端 + React 前端**），不需要安装 Python 或 Electron。

- 程序版本：**4.6.0**
- 内置内核：**ZerolSTUN 1.0.2**（Windows `core\zerolstun.exe`，Linux `core/zerolstun`，主程序自动查找）

---

## 三步上手

1. Windows 双击程序目录里的 **`ZerolSTUN.exe`**；Linux 运行 **`./ZerolSTUN`**（或桌面/应用菜单的 ZerolSTUN 图标）。
2. 「游戏预设」里选游戏，或选「自定义」手动填目标 IP（默认 `127.0.0.1` 本机）和端口。
3. 点「启动打洞」，等日志出现 `tcp://内网地址 <--ZerolSTUN--> tcp://公网地址`，把公网地址发给朋友。

点「停止」结束；正常 1～2 秒内会删除 UPnP 映射并释放端口。

窗口为无边框样式：拖动顶部标题栏移动，双击标题栏最大化/还原；右上角是自绘的最小化、最大化、关闭按钮；月亮/太阳图标切换浅色/深色主题。

## Linux 版

- 发布目录里是 `ZerolSTUN`（GUI）与 `core/zerolstun`（内核）两个 ELF 可执行文件，无需安装 Go 或 Node。程序仍是便携式：配置、黑名单、数据、日志都在程序目录下，所以要把整个目录放在当前用户可写的位置（如 `~/ZerolSTUN`），不要只把可执行文件挪到 `/usr/local/bin`。
- 运行 GUI 需要系统已有 GTK4、WebKitGTK 6.0、libsoup 3。GNOME/Wayland 会话下若同时有 Xwayland，程序默认用 `GDK_BACKEND=x11` 运行（自定义无边框标题栏的拖动、最大化走已验证的 X11 路径）；需要原生 Wayland 时可自己设 `GDK_BACKEND=wayland`，纯 Wayland 无 X 显示的环境不会强行改后端。
- 打开日志/程序目录、打开外部链接走 `xdg-open`；停止超时会按进程组结束内核；局域网已连接玩家从 `/proc/net/tcp` 识别。TCP 延迟用 Linux `TCP_INFO` 读取，和 Windows 一样每约 3 秒采样一次。
- Linux 凭证：`enc:v1:` 密文由本机随机密钥文件 `~/.config/zerolstun/secret.key`（0600）做 AES-256-GCM 加解密；密钥丢失、换用户或换机器后需重新填写凭证。Windows 的 DPAPI 密文不能拿到 Linux 上解密。
- Linux 防火墙要按**实际绑定的 `bind_port`** 放行（例如固定 `25565`：`sudo ufw allow 25565/tcp`、`sudo ufw allow 25565/udp`，IPv4/IPv6 按需）；改端口后要重新放行并重启映射。UPnP 依赖路由器与网络允许 SSDP；若路由器只响应单播 M-SEARCH（默认网关 `<网关IP>:1900`），可加用户级 SSDP 中继脚本/服务，否则程序自动回退纯 STUN。
- Linux 构建：Linux 源码独立在 `源码/Linux/`（`kernel/`、`gui/`、`build-linux.sh`）；在仓库根执行 `bash 源码/Linux/build-linux.sh`。默认需要 Go 1.27+、gcc、pkg-config、`libgtk-4-dev`、`libwebkitgtk-6.0-dev` 与前端构建所需 Node/npm；已有 `frontend/dist` 时可设 `ZEROLSTUN_SKIP_FRONTEND=1`。也可以设 `ZEROLSTUN_PUREGO=1` 用 Wails 的 purego 后端（`CGO_ENABLED=0`、`-tags "purego production"`）：不需要 gcc 和 GTK/WebKit 的 `-dev` 开发包，运行仍需要 GTK4/WebKitGTK 6.0 运行库。产物在 `gui/dist/ZerolSTUN-v<版本>-linux-<架构>/` 与同名 `.tar.gz`、`.sha256`。Windows 源码是另一套独立的 `源码/Windows/`（构建入口 `源码/Windows/build.ps1`）。

## 功能

- **打洞与转发**：ZerolSTUN 原生 TCP/UDP 端口映射与转发，支持多端口（如瓦尔海姆 `2456,2457`、方舟 `7777,7778,27015`，最多 8 个）；
- **模式**：转发模式（socket 内置转发 / none 只打映射不转发）、测试模式（内置 `It works!` TCP/UDP 服务）；
- **UPnP**：可选自动发现路由器并添加/续期/退出删除映射，失败时回退纯 STUN；
- **已连接 IP**：玩家列表、延迟曲线（TCP 内核 RTT 采样，约 3 秒一次）、断开/拉黑（临时或永久）；
- **NAT 类型检测**：调用 `zerolstun natprobe --json`，多台 STUN 交叉验证 NAT1–NAT4；
- **端口探测提示**：内网端口可连接性、目标端口未开提示；公网端口由第三方检查服务确认，未明确确认时只显示“未确认”，不再误报“未开放/被防火墙拦截”；TCP 目标端口未就绪且开启重试时每 3 秒重探；
- **开服通知**：QQ/163/126 邮箱、PushPlus、企业微信/钉钉/飞书 Webhook、Telegram；
- **站点状态推送（默认开启，未配置地址/密钥文件时不发送）**：按通用状态推送协议（HMAC-SHA256 签名）把游戏服状态主动推送到自建站点；推送地址、密钥文件路径、推送标识、服务端版本与最大人数都在本地配置，程序不内置任何域名、路径或密钥；在线人数按有效游戏连接数自动统计（排除内网直连、本机公网 IP 回连、外部端口探测服务 IP 与运营商 CGNAT 等非游戏连接）；在线 / 离线 / 繁忙自动判断并推送（繁忙直接发送 `state:"busy"`，不占用 `note`），维护/更新与停服在面板手动推送并带说明；面板提供「自动模式」开关（默认开启，关闭后自动变化不再覆盖，改为手动推送维护/更新、停服；再次打开立即恢复自动判断并推送）；在线每 12 秒心跳，停止推送 `offline`；每次推送附带 `member_ips`（本次运行期间连接过游戏的有效玩家来源 IP，与在线人数同规则过滤、去重归一化、最多 512 个），供站点识别游戏纪念相册成员；
- **域名**：在「高级选项」填自己的域名，复制/通知使用 `域名:端口` 并核对解析；
- **SRV 自动维护**：在「高级选项」开启后，映射成功时通过 Cloudflare API 自动创建/更新 `服务.协议.SRV域名` 的 SRV 记录（服务名默认 `_minecraft`；内置预设：Minecraft Java `_minecraft._tcp` 25565、TeamSpeak 3 `_ts3._udp` 9987、Mumble `_mumble._tcp` 64738、SIP `_sip._udp` 5060、XMPP `_xmpp-client._tcp` 5222，也可自定义；目标为 SRV 域名本身，端口为当前公网端口）；「SRV 域名」可单独填写（如 `MC.Example.com`，留空则用上面的域名）；需填 Cloudflare API Token（权限 `Zone:Read` + `DNS:Edit`）和本地端口（默认 `25565`，只处理目标端口等于它的那一路映射，协议需与上方 UDP 开关一致）；停止程序不会删除 SRV 记录；SRV 目标域名本身还必须有一条可解析的 A/AAAA 或 CNAME 记录（指向本机公网 IP），「核对」会同时检查主域名与 SRV 目标域名并分别显示状态；
- **诊断包**：导出脱敏配置、网络信息与最近日志；
- **代码签名与内核完整性校验**：Windows 主程序、安装包与内核 exe 带 Authenticode 签名（当前为自签名证书 `CN=初柊, O=ZerolOwO`，其他电脑需导入并信任该证书才不提示未知发布者），Linux 不做代码签名；GUI 启动内核前会校验内核（Windows `core\zerolstun.exe`、Linux `core/zerolstun`）的 SHA256 与构建时预期值，不一致（被替换或版本不匹配）时拒绝启动。

## 硬性前提

- 运营商给的是 NAT1（全锥型）；对称型 NAT（NAT4）打不了洞，这是协议限制；
- 路由器 UPnP 或 DMZ 至少开一个（关闭时通常只能靠纯 STUN 且可能被过滤）；
- 系统防火墙放行对应端口（UDP 游戏还要放行 UDP）。

## 文件说明

| 文件/目录 | 说明 |
|---|---|
| `ZerolSTUN.exe` | 主程序（Wails v3） |
| `core\zerolstun.exe` | ZerolSTUN 内核（1.0.2），主程序自动查找（旧版同目录 `zerolstun.exe` 仍兼容） |
| `ZerolSTUN`、`core/zerolstun` | Linux 版主程序与内核（ELF，无扩展名，1.0.2） |
| `zerolstun_config.jsonc` | 配置文件（含口令请勿外发；旧版配置文件/数据目录首次启动自动迁移） |
| `blacklist.json` | 黑名单 |
| `ZerolSTUNData/` | 数据目录：ip2region 离线库、邮件头像、许可证 |
| `logs/` | 运行日志与崩溃日志 |
| `使用说明.md` | 详细使用说明 |
| `源码/Windows/`、`源码/Linux/` | 两套独立的平台源码（各自有 `kernel/`、`gui/`）；`源码/Windows/build.ps1` 重建 Windows，`源码/Linux/build-linux.sh` 重建 Linux |

## 许可与出处

ZerolSTUN 图形界面源码按 **GPL-3.0-or-later** 开源分发，不提供任何担保。
ZerolSTUN 内核为独立闭源组件（仅以可执行文件随程序分发，不公开源代码）。
许可证全文见 `ZerolSTUNData/GPL-3.0.txt`，第三方组件说明见 `ZerolSTUNData/第三方组件与许可.txt`。

## 安全提示

打洞之后端口在公网上，扫到的人都能连，能否进入由你的游戏或服务决定——不要把 RDP、SMB、无密码后台暴露出去。
配置里的邮箱授权码、Webhook token 与 Cloudflare API Token 等凭证在 `zerolstun_config.jsonc` 中以密文保存（`enc:v1:`，Windows 用当前用户 DPAPI，Linux 用本机密钥文件 AES-256-GCM，界面中仍明文显示/填写）；换电脑、换系统用户、重装系统或删除本机密钥文件后需要重新填写这些凭证。站点状态推送只保存推送地址与本地密钥文件路径，密钥内容在发送时读取，不写入配置、日志或诊断包。该文件仍请勿外发（其中还有邮箱、域名等普通信息；排错请用「导出诊断包」，已脱敏）。建议 Cloudflare API Token 只授予 `Zone:Read` + `DNS:Edit` 并限制到自己的域名 Zone。
