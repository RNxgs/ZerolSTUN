import { useMemo, useState } from 'react'
import {
  Activity,
  ChevronDown,
  Eye,
  EyeOff,
  Globe2,
  Network,
  RotateCw,
  SlidersHorizontal,
  Target,
} from 'lucide-react'
import type { Config, DomainStatus } from '../types'
import { PRESETS } from '../types'
import { Card, Field, Select, Switch } from './ui'

export const METHOD_OPTIONS = [
  { value: 'socket', label: 'socket · 内置转发' },
  { value: 'none', label: 'none · 只打映射不转发' },
]

const SRV_PROTO_OPTIONS = [
  { value: '_tcp', label: 'TCP · _tcp' },
  { value: '_udp', label: 'UDP · _udp' },
]

const SRV_SERVICE_PRESETS = [
  { name: 'Minecraft Java', service: '_minecraft', proto: '_tcp', port: '25565' },
  { name: 'TeamSpeak 3', service: '_ts3', proto: '_udp', port: '9987' },
  { name: 'Mumble', service: '_mumble', proto: '_tcp', port: '64738' },
  { name: 'SIP', service: '_sip', proto: '_udp', port: '5060' },
  { name: 'XMPP', service: '_xmpp-client', proto: '_tcp', port: '5222' },
]

export function ConfigPanel({
  config,
  onChange,
  localIps,
  domain,
  onCheckDomain,
  onOpenNat,
}: {
  config: Config
  onChange: (patch: Partial<Config>) => void
  localIps: string[]
  domain: DomainStatus
  onCheckDomain: () => void
  onOpenNat: () => void
}) {
  const presetValue = useMemo(() => {
    const normalized = config.target_port
      .split(/[,;、，；\s]+/)
      .filter(Boolean)
      .join(',')
    const hit = PRESETS.find(
      (p) => p.ports.join(',') === normalized && p.udp === config.udp,
    )
    return hit ? hit.name : '自定义'
  }, [config.target_port, config.udp])

  const presetOptions = useMemo(() => {
    const single = PRESETS.filter((p) => p.ports.length === 1)
    const double = PRESETS.filter((p) => p.ports.length === 2)
    const triple = PRESETS.filter((p) => p.ports.length >= 3)
    const toOption = (p: (typeof PRESETS)[number]) => ({
      value: p.name,
      label: `${p.name} · ${p.udp ? 'UDP' : 'TCP'} ${p.ports.join('/')}`,
    })
    return [
      { value: '自定义', label: '自定义' },
      ...single.map((p) => ({ ...toOption(p), group: '单端口' })),
      ...double.map((p) => ({ ...toOption(p), group: '双端口' })),
      ...triple.map((p) => ({ ...toOption(p), group: '三端口' })),
    ]
  }, [])

  const applyPreset = (name: string) => {
    const preset = PRESETS.find((p) => p.name === name)
    // 选「自定义」只是表示接下来手动填端口，不能把用户已经填好的端口清空。
    if (!preset) return
    onChange({ target_port: preset.ports.join(','), udp: preset.udp, mode: 'forward', method: 'socket' })
  }

  const bindOptions = [
    { value: '0.0.0.0', label: '0.0.0.0 · 自动选择' },
    ...localIps.map((ip) => ({ value: ip, label: ip })),
  ]
  if (config.bind_ip && !bindOptions.some((o) => o.value === config.bind_ip)) {
    bindOptions.push({ value: config.bind_ip, label: `${config.bind_ip} · 当前配置` })
  }

  const testMode = config.mode === 'test'
  const noForward = !testMode && config.method === 'none'
  const noTarget = testMode || noForward
  const [showSrvToken, setShowSrvToken] = useState(false)
  const srvDomain = config.srv_domain.trim() || config.domain.trim() || '域名'
  const srvService = (() => {
    const s = config.srv_service.trim()
    if (!s) return '_minecraft'
    return s.startsWith('_') ? s : `_${s}`
  })()
  const srvProto = (() => {
    const p = config.srv_proto.trim().toLowerCase()
    return p === 'udp' || p === '_udp' ? '_udp' : '_tcp'
  })()
  const srvPresetValue = useMemo(() => {
    const hit = SRV_SERVICE_PRESETS.find(
      (p) => p.service.toLowerCase() === srvService.toLowerCase() && p.proto === srvProto,
    )
    return hit ? hit.name : '自定义'
  }, [srvService, srvProto])
  const srvPresetOptions = useMemo(
    () => [
      { value: '自定义', label: '自定义' },
      ...SRV_SERVICE_PRESETS.map((p) => ({
        value: p.name,
        label: `${p.name} · ${p.service}.${p.proto}`,
      })),
    ],
    [],
  )
  const applySrvPreset = (name: string) => {
    const preset = SRV_SERVICE_PRESETS.find((p) => p.name === name)
    if (!preset) return
    onChange({ srv_service: preset.service, srv_proto: preset.proto, srv_port: preset.port })
  }

  return (
    <div className="stack">
      <Card
        title="转发目标"
        icon={<Target size={16} />}
        actions={<span className="badge-soft">模式 {testMode ? '测试' : noForward ? '只映射' : '转发'}</span>}
      >
        <div className="form">
          <Field label="游戏预设">
            <Select value={presetValue} options={presetOptions} onChange={(v) => applyPreset(v)} placeholder="选择游戏" />
          </Field>

          {presetValue === '自定义' && (
            <Field label="游戏名称">
              <input
                className="input"
                value={config.custom_game}
                placeholder="可选"
                onChange={(e) => onChange({ custom_game: e.target.value })}
              />
            </Field>
          )}

          <div className={`form-row ${noTarget ? 'is-disabled' : ''}`}>
            <Field label="目标 IP">
              <input
                className="input mono"
                value={config.target_ip}
                disabled={noTarget}
                spellCheck={false}
                onChange={(e) => onChange({ target_ip: e.target.value.trim() })}
              />
            </Field>
            <Field label="目标端口">
              <input
                className="input mono"
                value={config.target_port}
                disabled={noTarget}
                placeholder="2456,2457"
                spellCheck={false}
                onChange={(e) => onChange({ target_port: e.target.value })}
              />
            </Field>
          </div>

          <div className="inline-row">
            <Switch
              checked={config.udp}
              onChange={(v) => onChange({ udp: v })}
              label="UDP 协议"
            />
          </div>
        </div>
      </Card>

      <Card title="打洞与保活" icon={<Network size={16} />}>
        <div className="form">
          <div className="form-row">
            <Field label="绑定 IP">
              <Select value={config.bind_ip || '0.0.0.0'} options={bindOptions} onChange={(v) => onChange({ bind_ip: v })} />
            </Field>
            <Field label="绑定端口">
              <input
                className="input mono"
                value={config.bind_port}
                placeholder="0"
                spellCheck={false}
                onChange={(e) => onChange({ bind_port: e.target.value })}
              />
            </Field>
          </div>

          <Field label="STUN 服务器">
            <input
              className="input mono"
              value={config.stun}
              placeholder="默认内置"
              spellCheck={false}
              onChange={(e) => onChange({ stun: e.target.value })}
            />
          </Field>

          <Field label="保活服务器">
            <input
              className="input mono"
              value={config.keepalive}
              placeholder="www.baidu.com"
              spellCheck={false}
              onChange={(e) => onChange({ keepalive: e.target.value })}
            />
          </Field>

          <Field label="保活间隔">
            <div className="input-unit">
              <input
                className="input mono"
                value={config.interval}
                spellCheck={false}
                onChange={(e) => onChange({ interval: e.target.value })}
              />
              <span>秒</span>
            </div>
          </Field>
        </div>
      </Card>

      <details className="card advanced">
        <summary className="card-head clickable">
          <span className="card-icon">
            <SlidersHorizontal size={16} />
          </span>
          <h2>高级选项</h2>
          <div className="grow" />
          <ChevronDown size={15} className="chevron" />
        </summary>
        <div className="card-body">
          <div className="form">
            {!testMode && (
              <Field label="转发方式">
                <Select
                  value={config.method === 'none' ? 'none' : 'socket'}
                  options={METHOD_OPTIONS}
                  onChange={(v) => onChange({ method: v as Config['method'] })}
                />
              </Field>
            )}

            <Field label="域名">
              <div className="input-with-action">
                <input
                  className="input mono"
                  value={config.domain}
                  placeholder="example.com"
                  spellCheck={false}
                  onChange={(e) => onChange({ domain: e.target.value })}
                />
                <button type="button" className="input-action" onClick={onCheckDomain} disabled={!config.domain.trim()}>
                  <RotateCw size={13} />
                  核对
                </button>
              </div>
            </Field>

            {config.domain.trim() && (
              <div className={`domain-status ${domain.state}`}>
                <Globe2 size={13} />
                <span>
                  {domain.state === 'checking' && '正在解析…'}
                  {domain.state === 'ok' && `已就绪 · ${domain.resolved}`}
                  {domain.state === 'stale' && `解析仍是 ${domain.resolved}`}
                  {domain.state === 'error' && '解析失败'}
                  {domain.state === 'idle' && '尚未核对'}
                </span>
              </div>
            )}
            {config.srv_enable && domain.srv_host && (
              <div className={`domain-status ${domain.srv_state || 'idle'}`}>
                <Globe2 size={13} />
                <span>
                  {domain.srv_state === 'ok' && `SRV 目标 ${domain.srv_host} 已就绪 · ${domain.srv_resolved}`}
                  {domain.srv_state === 'stale' && `SRV 目标 ${domain.srv_host} 解析为 ${domain.srv_resolved}，与本机公网 IP 不一致`}
                  {domain.srv_state === 'error' && `SRV 目标 ${domain.srv_host} 无法解析（需要 A/AAAA/CNAME 记录）`}
                  {(!domain.srv_state || domain.srv_state === 'idle' || domain.srv_state === 'checking') &&
                    `SRV 目标 ${domain.srv_host}：尚未核对`}
                </span>
              </div>
            )}

            <div className="toggle-list">
              <div className="toggle-line">
                <p>UPnP 端口映射</p>
                <Switch checked={config.upnp} onChange={(v) => onChange({ upnp: v })} />
              </div>
              <div className="toggle-line">
                <p>端口未就绪时重试</p>
                <Switch checked={config.retry} onChange={(v) => onChange({ retry: v })} />
              </div>
              <div className="toggle-line">
                <p>地址变化后退出</p>
                <Switch checked={config.quit_on_change} onChange={(v) => onChange({ quit_on_change: v })} />
              </div>
              <div className="toggle-line">
                <p>详细日志</p>
                <Switch checked={config.verbose} onChange={(v) => onChange({ verbose: v })} />
              </div>
              <div className="toggle-line">
                <p>自动维护 SRV 记录</p>
                <Switch checked={config.srv_enable} onChange={(v) => onChange({ srv_enable: v })} />
              </div>
            </div>

            {config.srv_enable && (
              <>
                <Field label="SRV 域名">
                  <input
                    className="input mono"
                    value={config.srv_domain}
                    placeholder="留空则用上面的域名，如 MC.Example.com"
                    spellCheck={false}
                    onChange={(e) => onChange({ srv_domain: e.target.value.trim() })}
                  />
                </Field>
                <Field label="服务预设">
                  <Select
                    value={srvPresetValue}
                    options={srvPresetOptions}
                    onChange={(v) => applySrvPreset(v)}
                    placeholder="选择服务"
                  />
                </Field>
                <Field label="SRV 服务名">
                  <input
                    className="input mono"
                    value={config.srv_service}
                    placeholder="_minecraft（TS3: _ts3，Mumble: _mumble）"
                    spellCheck={false}
                    onChange={(e) => onChange({ srv_service: e.target.value.trim() })}
                  />
                </Field>
                <Field label="协议">
                  <Select
                    value={srvProto}
                    options={SRV_PROTO_OPTIONS}
                    onChange={(v) => onChange({ srv_proto: v })}
                  />
                </Field>
                <Field label="Cloudflare API Token">
                  <div className="input-with-icon">
                    <input
                      className="input mono"
                      type={showSrvToken ? 'text' : 'password'}
                      value={config.srv_token}
                      placeholder="Zone:Read + DNS:Edit 权限的 Token"
                      spellCheck={false}
                      onChange={(e) => onChange({ srv_token: e.target.value.trim() })}
                    />
                    <button
                      type="button"
                      className="input-eye"
                      onClick={() => setShowSrvToken((v) => !v)}
                      aria-label="显示 Cloudflare API Token"
                    >
                      {showSrvToken ? <EyeOff size={14} /> : <Eye size={14} />}
                    </button>
                  </div>
                </Field>
                <Field label="本地端口">
                  <input
                    className="input mono"
                    value={config.srv_port}
                    placeholder="25565"
                    spellCheck={false}
                    onChange={(e) => onChange({ srv_port: e.target.value })}
                  />
                </Field>
                <div className="domain-status idle">
                  <span>
                    映射成功时自动把 {srvService}.{srvProto}.{srvDomain} 的 SRV 指向 {srvDomain} 的公网端口（需与映射协议一致）。
                    SRV 目标域名 {srvDomain} 本身还必须有一条可解析的 A/AAAA/CNAME 记录。
                  </span>
                </div>
              </>
            )}

            <button type="button" className="link-row" onClick={onOpenNat}>
              <Activity size={14} />
              检测 NAT 类型
              <span className="grow" />
            </button>
          </div>
        </div>
      </details>
    </div>
  )
}
