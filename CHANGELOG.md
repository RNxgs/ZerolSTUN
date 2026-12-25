# 更新日志

## 4.6.0 — 2026-12-26（Linux 版 + 问题修复）

### 新平台：Linux（x86_64）

- 新增 Linux 图形界面与内核的正式版本，打包含 Windows 的全部主要功能：TCP/UDP 映射与转发、端口映射/转发到本机目标、测试模式（`It works!`）、UPnP、NAT1–NAT4 检测、已连接 IP / 延迟曲线 / 断开与拉黑、开服通知、站点状态推送、域名与 Cloudflare SRV 自动维护。
- Linux 平台实现：`xdg-open` 打开目录/链接；进程组强杀内核；从 `/proc/net/tcp` 读取局域网已连接玩家；`TCP_INFO` 读取 TCP 内核 RTT；诊断包使用 `ip addr`/`ip route`；内核文件名为 `core/zerolstun`。
- Linux 凭证用本机随机密钥文件 `~/.config/zerolstun/secret.key`（0600）做 AES-256-GCM；Windows 仍为当前用户 DPAPI，两者密文不能跨系统解密，需重新填写凭证。
- GUI 在 Linux 上默认使用 Wails v3 + GTK4 + WebKitGTK 6.0；在带 Xwayland 的 Wayland 会话中默认 `GDK_BACKEND=x11`（可通过显式环境变量覆盖）。可用 `ZEROLSTUN_PUREGO=1` 走无 cgo 的 purego 构建。
- 文档补充：Linux 防火墙按实际 `bind_port`（TCP/UDP、IPv4/IPv6）放行；路由器不响应 SSDP 组播时可通过单播 M-SEARCH 到默认网关 1900 端口的中继解决；UPnP 失败时回退纯 STUN。

### 修复

- **WAN 端口探测误报**：外部检查服务返回 `closed` 或不可用不再当作定论。只有明确 `open` 才显示 `open`（可连接），其余显示 `unknown`（未确认）；原来的 `hole_punching_failed` / `behind_firewall` 警告改为 `wan_unverified`，并明确提示可能是路由器不支持 NAT 回环或外部检测服务不可用，以外部实际连接为准。
- **目标端口未就绪重试**：`--retry=true` 且 TCP 转发时，目标端口 `closed` 后每 3 秒重探一次并发出 `probe(lan)` 日志，变为 `open` 即停止；`--retry=false` 只探测一次。STUN/打洞失败时的重试保持原语义。
- **UDP 实例的 UPnP 事件 `proto`** 从写死的 `tcp` 修正为当前实例协议（`udp`）；`protocol` 字段不变。
- **域名核对同时检查 SRV 目标域名**：开启「自动维护 SRV 记录」后，核对会解析 `srv_domain`（留空回退 `domain`）并显示「已就绪 / 无法解析 / 与本机公网 IP 不一致」；异常会 toast 提示并写入日志。核对前会先保存当前配置，避免防抖造成用旧设置检查。
- **CLI `--help` 与文档**：修正 `--mode test`、`--no-forward` 等过时“当前版本不支持”的说明；更新 `--retry`、`--proto`、`--keepalive` 帮助；接口文档同步 `wan_unverified` 与 `probe` 新语义。

### 工程与打包

- Windows 与 Linux 源码按平台彻底分家：`源码/Windows/`、`源码/Linux/` 各为完整独立副本（无软链/共享文件，只保留本平台实现）；构建脚本分别为 `源码/Windows/build.ps1` 与 `源码/Linux/build-linux.sh`（支持 `ZEROLSTUN_PUREGO=1`）。公开仓库只包含 GUI 源码，内核源码在私有仓库维护。
- Windows 构建脚本每次从内核源码重编内核、签名、取 SHA256 注入 GUI 完整性校验，再构建/签名 GUI 与便携 zip；NSIS 安装包脚本同步适配新目录。新增公开版构建脚本对“只有内核二进制、没有内核源码”的支持（从 Releases 取 `core\zerolstun.exe` 或 `core/zerolstun`）。
- 版本号保持 `4.6.0`；本次同时更新 Windows 便携包、安装包并首次发布 Linux x86_64 包。各包 SHA256 见对应的 Release 说明和 `.sha256` 文件。

## 4.6.0 — 2026-12-21

- 站点状态推送（ZerolWeb）：默认开启，支持在线/离线/繁忙自动状态与维护/更新、停服手动状态，在线人数与成员来源 IP（`member_ips`）上报；HMAC-SHA256 签名、12 秒心跳与失败退避重试。
- 新增站点推送弹窗与自动模式开关；推送地址/密钥路径脱敏。
- Windows 构建脚本移除本机工具路径硬编码。
