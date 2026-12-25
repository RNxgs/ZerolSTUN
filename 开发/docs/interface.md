# ZerolSTUN 对外接口约定（v1）

本文件是 ZerolSTUN 内核与 ZerolMP、ZerolSTUN 图形界面、ZerolFS 之间的正式接口约定。
来源：GUI 与 ZerolFS 的需求由内核侧合并定稿。
字段与行为只增不改；新增字段/事件必须向后兼容（消费者忽略未知字段与未知 `type`）。接口变更直接同步本文件。

## 1. 进程模型与通用约定

- 可执行文件名固定 `zerolstun.exe`，单进程，不 fork / 不 daemonize / 不起子进程。
- 一个进程只管一个端口映射；GUI 多端口时按端口各起一个 `zerolstun.exe map` 实例。
- 落地位置：ZerolFS 放 `bin\zerolstun\zerolstun.exe`；GUI 放自己的程序目录，进程名保持 `zerolstun.exe`。
- `stdout`：只输出 JSON 行（JSONL，UTF-8，每行一个完整 JSON 对象、写完立即 flush、行内无换行、无 ANSI 颜色）。不再输出旧版的 `<--Natter-->` / `[PEER]` / `[STAT]` 文本，不把日志混进 stdout。
- `stderr`：只输出给人看的普通文本诊断（一行一条、无 ANSI 颜色、带简单时间戳，不做多行动画/进度条）。
- 所有事件公共字段：
  - `v`：整数，当前为 `1`；
  - `type`：事件类型；
  - `ts`：Unix 毫秒整数；
  - 与映射相关的事件带 `proto`（`tcp` | `udp`）与 `bind_port`（实际绑定的本地端口整数，`bind_port=0` 时为内核实际选中的端口）。
- IP 一律纯 IPv4 字符串（不带 `tcp://`、不带方括号）；端口为整数 `1..65535`。
- 事件顺序与时机是契约的一部分，见第 4 节。

## 2. 子命令 `map`

```
zerolstun map --proto tcp|udp
  [--bind-ip 0.0.0.0]
  [--bind-port 0]
  [--target 127.0.0.1:328]
  [--target-ip 127.0.0.1] [--target-port 328]
  [--stun host:port,host:port]
  [--keepalive host[:port]]
  [--interval 15]
  [--upnp auto|off]
  [--mode forward|test]
  [--quit-on-change[=true|false]]
  [--retry[=true|false]]
  [--verbose[=true|false]]
```

约定与默认值：

| 参数 | 默认 | 说明 |
|---|---|---|
| `--proto` | `tcp` | `tcp` 或 `udp`；v1 第一阶段只实现 `tcp`，`udp` 见第 9 节阶段计划 |
| `--bind-ip` | `0.0.0.0` | `0.0.0.0` 自动选出口网卡局域网 IPv4，也可指定本机 IPv4 |
| `--bind-port` | `0` | `0` 随机、`1..65535` 固定 |
| `--target` / `--target-ip` + `--target-port` | `--target-ip 127.0.0.1` | `--target` 为 `ip:port` 简写；与 `--target-ip/--target-port` 同时给且冲突时按 `invalid_args` 退出 2。转发模式下必须能确定目标端口 |
| `--stun` | 空 = 内置列表 | 填了只用填的，`host[:port]` 逗号分隔，端口默认 3478 |
| `--keepalive` | 空 = 按协议默认（TCP `www.baidu.com:80`，UDP `119.29.29.29:53`） | 保活/续期目标主机，不是秒数；只支持一个 |
| `--interval` | `15` | 保活与重探间隔秒 |
| `--upnp` | `off` | `auto` 开启 UPnP/IGD 自动发现；`off` 关闭；兼容写 `true`=`auto`、`false`=`off`。失败非致命 |
| `--mode` | `forward` | `forward` 转发；`test` 内置 It works! 服务（不转发、无需目标端口；TCP 返回 HTTP 200 页面（含 ZerolSTUN 字样），UDP 回 `It works! - ZerolSTUN`；`mapping.target` 为空，不产生 `peer_join`/`peer_leave`） |
| `--quit-on-change` | `false` | `false`：映射变化进程内重打洞并再次发 `mapping`；`true`：映射变化后发事件并以退出码 0 退出 |
| `--retry` | `true` | STUN/打洞失败是否持续重试（`false` 时失败即 `fatal:true` 并以退出码 4 退出）；TCP 转发模式下为 `true` 时，目标端口未就绪还会每 3 秒重探一次，直到变为可连接（`false` 不重探） |
| `--verbose` | `false` | 附加诊断：stderr 更详细，事件可带 `debug` 对象（不改已有字段语义） |

- `-m socket` 不需要传；旧 `-b/-t/-p/-k/-U` 短参数不保留（调用方改用上述长参数），旧 `-k <秒>` 对应 `--interval <秒>`。
- `--no-forward`：只打映射不转发（对应旧 method=`none`），无需指定目标端口；不监听/不转发、不产生 `peer_join`/`peer_leave`，其余事件同正常转发。不能与 `--mode test` 同时使用。

## 3. stdin 控制命令

一行一条，大小写不敏感，首尾空白忽略；未知命令写 stderr 警告并忽略，不崩溃。

| 命令 | 行为 |
|---|---|
| `quit` | 优雅停止（同 EOF） |
| EOF（stdin 关闭） | 同 `quit`，防止父进程退出后残留映射/孤儿进程 |
| `drop <tcp\|udp>://<ip>:<port>` | 立即断开匹配的活动会话，发 `peer_leave`（`reason:"dropped"`） |
| `ban <ip> [seconds]` | 断开该 IP 现有会话并拒绝其新连接；省略或 `0` 为永久。带秒数时由**内核**到期自动解除（不需要调用方再发 `unban`） |
| `unban <ip>` | 手动提前解除封禁 |

## 4. stdout JSON 事件

通用信封见第 1 节。以下字段除标注“可选”外均会给出。

### 4.1 `mapping`

```json
{"v":1,"type":"mapping","proto":"tcp","ip":"203.0.113.10","port":54321,"local":"192.168.1.2:8792","bind_port":8792,"target":"127.0.0.1:328","upnp":false,"ts":1766140000123}
```

- `ip`/`port`：公网映射 IP 与端口（旧版文本输出的地址）。
- `local`：内网 IP:实际绑定端口；`bind_port`：实际绑定端口；`target`：转发目标 `ip:port`；`upnp`：本映射是否经 UPnP。
- **时机**：TCP 在监听 socket 已就绪、转发路径可接受连接之后发；首次拿到发一次；之后 IP 或端口任一变化都重新发（IP 变端口不变也发）。
- 收到新的 `mapping` 表示旧错误状态可清除。

### 4.2 `peer_join`

```json
{"v":1,"type":"peer_join","proto":"tcp","ip":"198.51.100.7","peer_port":41234,"local_port":50123,"bind_port":8792,"ts":1766140001234}
```

- `ip`/`peer_port`：外部客户端 IP 与源端口（`in.RemoteAddr()`）。
- `local_port`：内核连接 `target` 时的本地源端口（`out.LocalAddr().Port`），等于目标服务 `accept()` 看到的客户端端口，供 ZerolFS 精确归属真实 IP。ZerolFS 强需求，必须有。
- **时机**：每个成功建立到目标的转发会话发一次，**在转发该会话任何数据之前**发；内网/回环对端也原样发（过滤由调用方做）；未能连上目标（如目标端口拒绝）不发 `peer_join`。

### 4.3 `peer_leave`

```json
{"v":1,"type":"peer_leave","proto":"tcp","ip":"198.51.100.7","peer_port":41234,"local_port":50123,"bind_port":8792,"reason":"client","ts":1766140042345}
```

- 与 `peer_join` 一一配对：每条发过 `peer_join` 的会话结束（正常/出错/被 drop/ban/退出）时发且只发一次。
- `reason`（可选，有则带）：`client`、`target`、`dropped`、`banned`、`shutdown`、`error`、`timeout`（UDP 会话空闲过期）。
- 不单独设 `peer_drop` 事件；drop/ban 造成的断开统一用 `peer_leave` + `reason`。

### 4.4 `peer_rtt`（TCP）

```json
{"v":1,"type":"peer_rtt","proto":"tcp","ip":"198.51.100.7","peer_port":41234,"local_port":50123,"rtt":12.5,"bind_port":8792,"ts":1766140004567}
```

- 约每 3 秒对活动 TCP 会话采样一次，`rtt` 为毫秒浮点（Windows `SIO_TCP_INFO` 读内核 RTT，不可用时跳过该会话）；UDP 无 RTT 数据时不发。

### 4.5 `peer_alive`（UDP）

```json
{"v":1,"type":"peer_alive","proto":"udp","ip":"198.51.100.7","peer_port":41234,"bind_port":8792,"ts":1766140004890}
```

- UDP 会话约每 10 秒一次，避免调用方按超时移除。

### 4.6 `stat`

```json
{"v":1,"type":"stat","proto":"tcp","bind_port":8792,"tcp":1,"tcp_max":256,"udp":0,"udp_max":256,"rx":12345,"tx":67890,"drop":0,"beat":42,"ts":1766140005000}
```

- 约每 5 秒一行，空闲无连接时也发。
- `tcp`/`tcp_max`：当前 TCP 转发连接数/上限（TCP 模式上限 256，UDP 模式为 0）；`udp`/`udp_max`：当前 UDP 会话数/上限（UDP 模式上限 256，TCP 模式为 0）。
- `rx`：累计字节，对端→目标；`tx`：累计字节，目标→对端。
- `drop`：主动丢弃计数；`beat`：内核心跳周期单调递增序号（看门狗用）。

### 4.7 `upnp`

```json
{"v":1,"type":"upnp","state":"mapped","detail":"已添加端口映射 8792","router":"192.168.1.1","local_port":8792,"external_port":8792,"protocol":"TCP","ttl":3600,"ts":1766140000200}
```

- `state`：`discovering` | `found` | `mapped` | `renewed` | `failed` | `deleted` | `disabled`。
- `proto`：当前实例协议（`tcp` 或 `udp`）；`protocol` 是 UPnP SOAP 用的 `TCP`/`UDP` 大写。两者一致。
- `detail`：中文可读原因/结果；`router`/`local_port`/`external_port`/`protocol`/`ttl` 可选。
- 非映射类 UPnP 失败不清除已有有效 `mapping`。

### 4.8 `probe`

```json
{"v":1,"type":"probe","proto":"tcp","bind_port":8792,"side":"lan","addr":"127.0.0.1:328","state":"open","ts":1766140000300}
```

- `side`：`lan` | `wan`；`addr`：`ip:port`；`state`：`open` | `closed` | `unknown`。`lan` 的 `closed` 表示本机连接目标端口被拒（可信）；`wan` 的第三方外部检查服务可能漏报，因此只有明确 `open` 才输出 `open`，服务返回 `closed` 或不可用一律输出 `unknown`（界面显示“未确认”）。
- 仅 TCP 转发模式在拿到/变更公网映射后探测一次：`lan` 探测目标端口 `targetIP:targetPort`；`wan` 探测公网映射 `ip:port`（经外部端口检查服务）。目标端口 `closed` 且 `--retry=true` 时，每 3 秒重探 `lan` 并每次发一条 `probe`，变为 `open` 后停止（`--retry=false` 只探测一次）。
- 诊断错误：目标端口 `closed` → `target_port_closed`（warn）；目标 `open` 但外部检查未能确认（`wan` 非 `open`，不论是本机不支持 NAT 回环还是检测服务不可用）→ `wan_unverified`（warn，只表示未确认，不代表被防火墙拦截或打洞失败）。旧版的 `behind_firewall` / `hole_punching_failed` 不再由内核发出。

### 4.9 `error`

```json
{"v":1,"type":"error","proto":"tcp","bind_port":8792,"level":"warn","code":"target_port_closed","message":"目标端口 328 未就绪，连接将失败","fatal":false,"retry_in":15,"ts":1766140002000}
```

- 不单独设 `warn` 事件类型；警告用 `type:"error"` + `level:"warn"`。
- `code` 稳定英文码，`message` 为中文可读文案（给用户看原因与怎么办，可另带诊断字段，不把原始 errno 作为唯一信息）；`fatal:true` 表示进程随后非零退出；`retry_in`（秒，可选）表示多久后重试。
- 稳定 `code` 清单：
  - `invalid_args`：参数/配置错误，`fatal:true`，退出码 2；
  - `bind_failed`：绑定/端口占用失败，`fatal:true`，退出码 3；
  - `stun_unavailable`：STUN 全部不可用，`warn`，通常 `fatal:false` 并重试；
  - `wan_unverified`：公网端口外部可达性未被第三方检查服务确认，`warn`，非致命；可能只是路由器不支持 NAT 回环或检测服务不可用，需要外部实际连接验证（旧版 `hole_punching_failed` / `behind_firewall` 已不再发出）；
  - `target_port_closed`：目标端口未开/连接被拒，`warn`，非致命，有效映射保持不变；
  - `upnp_failed`：UPnP 发现/添加/续期失败，`warn`，非致命（无路由器也继续走纯 STUN）；
  - `keepalive_broken`：保活断开，`warn`；
  - `mapping_changed`：映射变化提示（默认继续重打洞并重发 `mapping`），`warn`；
  - `kernel_stalled`：看门狗判定转发卡死，`level:"error"`，`fatal:true`，退出码 5；
  - `fatal`：其他致命错误，`fatal:true`。

### 4.10 `state`（可选）

```json
{"v":1,"type":"state","proto":"tcp","bind_port":8792,"state":"punching","detail":"正在探测公网映射","ts":1766140000100}
```

- `state`：`starting` | `waiting_target` | `punching` | `mapping` | `forwarding` | `stopping`。不发送时调用方可由 `mapping` / `probe` / `error` 推导。

### 4.11 `exiting`

```json
{"v":1,"type":"exiting","code":0,"reason":"quit","ts":1766140009000}
```

- 退出前最后一行，`code` 与进程退出码一致，`reason` 简短英文（如 `quit`、`eof`、`signal`、`fatal`、`quit_on_change`）。

## 5. 退出码与生命周期行为

| 退出码 | 含义 |
|---|---|
| 0 | 优雅停止（`quit`/EOF/信号）或 `--quit-on-change` 触发 |
| 2 | 参数/配置错误（`invalid_args`） |
| 3 | 绑定失败/端口占用（`bind_failed`） |
| 4 | STUN/映射致命失败（`--retry=false` 时） |
| 5 | 内部错误/看门狗判死（`kernel_stalled`） |

- **启动期致命错误要快**：参数错误、绑定失败须在 2 秒内把明确原因写到 stderr、发 `fatal:true` 的 `error` 事件并以对应非零码退出（stderr 最后几行即失败原因）。
- **STUN 失败**：默认 `--retry=true`：发 `error`（`stun_unavailable`，`level:"warn"`，`fatal:false`，带 `retry_in`），进程保持存活并重试；`--retry=false`：发 `fatal:true` 并以退出码 4 退出。
- **目标端口未开**：不致命，保持运行；发 `target_port_closed`（warn）与 `probe(lan,closed)`，保留当前 `mapping`，后续目标就绪即可转发。`--retry=true` 时内核每 3 秒重探 `lan` 并更新状态（变为 `open` 即停止重探）；`--retry=false` 不重探，也不因目标端口未开而退出。
- **映射变化**：默认进程内重打洞，成功后再次发 `mapping`（IP 或端口变化都发），进程不退出；`--quit-on-change=true` 时发 `mapping` 变化（或 `mapping_changed` 提示）后以退出码 0 退出。
- **UPnP**：`auto` 时发现→添加→按 `--interval` 续期→退出时尽力删除自己添加的映射；失败只发 `upnp`/`error(upnp_failed)`，不影响 STUN 打洞与退出码；`off` 时完全不扫描 UPnP。运行中切换开关由调用方重启进程完成，内核不做热切换。
- **优雅停止**：stdin `quit`/EOF 或 SIGINT/SIGTERM 时：停止接受新连接 → 关闭活动连接（发 `peer_leave`，`reason:"shutdown"`）→ 关闭监听/socket/保活 → 尽力删除 UPnP 映射 → 发 `exiting` → 退出码 0。典型 1 秒内完成，最长不超过 8 秒；退出后立即释放 `bind_port`，调用方可在 0.2 秒后重启。

## 6. `natprobe`

```
zerolstun natprobe --json [--servers host:port,...] [--per-probe-ms 1500] [--timeout-sec 15]
```

- `--json` 可传，输出始终是单个 JSON 对象（不是 JSONL）；stdout 不混日志，诊断走 stderr。
- 默认 `--per-probe-ms 1500`、`--timeout-sec 15`（与 GUI 约 12–15 秒总超时一致）；单台失败重试一次（`natProbeTries=2`），按 server 去重匹配。
- 字段只增不改：
  - 顶层：`type`（`NAT1`–`NAT4` 或 `NAT未知`，GUI 把 `NAT未知` 映射为 null）、`code`（0 未知 / 1–4）、`servers`、`votes`、`duration_ms`、`probes[]`；
  - `probes[]`：`server`、`type`、`ok`（布尔，`error` 为空即 `true`）、`error`（可读中文原因；空 = 成功）、`duration_ms`，诊断字段 `mapped`、`other`、`symmetry`、`change_ip`、`change_port`。
- 不可用/无法解析/无响应等错误保持中文可读，不把原始 errno 作为唯一信息。

## 7. 版本

- `zerolstun version`（及 `--version` / `-v`）输出 `zerolstun <版本>`，供 GUI/日志显示。

## 8. 附：与两份需求来信的命名取舍

- 事件公共字段统一 `v:1` + `type` + `ts`（Unix 毫秒整数）+ `proto` + `bind_port`。
- `mapping` 统一用 `ip`/`port` 表示公网地址（不另设 `public` 字符串）；`local` 为内网 `ip:port`。
- 对端事件统一用 `peer_port`（不用笼统的 `port`）+ `local_port`。
- `stat` 统一采用短名 `rx`/`tx`/`drop`/`beat`（对应旧 `[STAT]`，语义：`rx` 对端→目标、`tx` 目标→对端）。
- 警告/错误统一为 `type:"error"` + `level:"warn"|"error"`（不设独立 `warn` 类型）。
- UPnP 事件的 `message` 统一为 `detail`。

## 9. 实施阶段（优先级）

1. `map --proto tcp`：映射/转发、`mapping`/`peer_join`/`peer_leave`/`stat`/`error`/`exiting`、stdin `quit`/EOF/`drop`/`ban`/`unban`。**已完成（2026-12-19）**。
2. `natprobe --json`：补 `probes[].ok`，默认 `--per-probe-ms 1500`、`--timeout-sec 15`，固定契约。**已完成（2026-12-19）**。
3. UPnP 生命周期完整并入（`--upnp auto|off`、`upnp` 事件 `discovering`/`found`/`mapped`/`renewed`/`failed`/`deleted`、续期、退出删除）。**已完成（2026-12-19）**；`mapping.upnp` 在 UPnP 映射生效后会以同一公网地址重发一次 `mapping` 更新为 `true`。
4. `map --proto udp` 通用端口转发 + `peer_alive`；`peer_rtt`、`probe` 按实现补。**已完成（2026-12-19）**：单 UDP socket 同时做 STUN 映射/保活/转发；首包建会话（`peer_join` 带 `local_port` = 发往目标的本地源端口），约每 10 秒 `peer_alive`，空闲 60 秒发 `peer_leave`（`reason:"timeout"`）；`drop`/`ban`/`unban`/退出同样适用；UPnP 用 UDP 协议。
5. `--mode test`、`--no-forward`、`--quit-on-change`、`--retry=false` 细分、看门狗（退出码 5）。**全部已完成（2026-12-19）**：看门狗约每秒刷心跳，停滞 ≥15s 发 `error(kernel_stalled, warn)`，≥30s 发 `error(kernel_stalled, error, fatal:true)` 并以退出码 5 退出；`peer_rtt`（TCP 3s）、`probe` 与 `hole_punching_failed`/`behind_firewall`/`target_port_closed` 诊断也已实现。
6. `punch` 子命令（GUI 当前不需要，留给 ZerolFS 等）；`state` 事件仍为可选未发。
