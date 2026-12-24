import { useEffect, useState } from 'react'
import { api } from './api'
import './tool-directory.css'
import { Icon } from './Icon'
import { ActionButton as Button, IntegrationPanel } from './IntegrationUI'
import type { DefaultsStatus } from './RuntimeSettings'
import type { DefaultsProgress } from './defaultsProgress'
import { beijingTime } from './time'

const groups = [['agents', 'Agent 角色', 'route'], ['skills', 'Skill 技能', 'book'], ['mcp', 'MCP 工具', 'link']] as const
function stateLabel(item: DefaultsStatus['items'][number]) { return !item.installed ? '未安装' : !item.enabled ? '已停用' : item.customized ? '已自定义' : '已安装' }

export default function RuntimeDefaults({
  status,
  busy,
  onDetect,
  onEdit,
  onStatusChange,
  onEnvironmentCheck,
  progress = [],
}: {
  status?: DefaultsStatus
  busy: boolean
  onDetect: () => void
  onEdit: (kind: 'agents' | 'skills' | 'mcp', id: string) => void
  onStatusChange?: (status: DefaultsStatus) => void
  onEnvironmentCheck?: () => void
  progress?: DefaultsProgress[]
}) {
  const [expanded, setExpanded] = useState<Record<string, boolean>>({ agents: false, skills: false, mcp: false })
  const [toolboxNotice, setToolboxNotice] = useState('')
  const [toolbox, setToolbox] = useState<{ configured: boolean; running: boolean; image: string; error?: string }>()
  const [toolboxBusy, setToolboxBusy] = useState<'configure' | 'start' | ''>('')

  useEffect(() => {
    let active = true
    void api<{ configured: boolean; running: boolean; image: string; error?: string }>('/api/runtime/toolbox')
      .then(value => { if (active) setToolbox(value) })
      .catch(reason => { if (active) setToolbox({ configured: false, running: false, image: 'hydrare-toolbox:local', error: reason instanceof Error ? reason.message : '读取 Docker 工具环境失败' }) })
    return () => { active = false }
  }, [])

  async function configureToolbox() {
    setToolboxBusy('configure')
    setToolboxNotice('')
    try {
      const value = await api<{ configured: boolean; running: boolean; image: string; error?: string }>('/api/runtime/toolbox/configure', {})
      setToolbox(value)
      setToolboxNotice(value.configured ? 'Docker 工具环境已配置，可以一键启动并检测。' : '镜像构建完成，但尚未检测到 hydrare-toolbox:local。')
    } catch (reason) {
      setToolboxNotice(reason instanceof Error ? reason.message : 'Docker 工具环境配置失败')
    } finally {
      setToolboxBusy('')
    }
  }

  async function startToolbox() {
    setToolboxBusy('start')
    setToolboxNotice('')
    try {
      const value = await api<{ configured: boolean; running: boolean; image: string; error?: string }>('/api/runtime/toolbox/start', {})
      setToolbox(value)
      setToolboxNotice(value.running ? 'Docker 工具环境已启动，正在检测工具版本…' : 'Docker 工具环境已启动。')
      onEnvironmentCheck?.()
    } catch (reason) {
      setToolboxNotice(reason instanceof Error ? reason.message : 'Docker 工具环境启动失败')
    } finally {
      setToolboxBusy('')
    }
  }

  const items = status?.items || [], installed = items.filter(i => i.installed).length
  const current = progress.at(-1), checked = [...progress].reverse().find(item => item.missing !== undefined)
  const missing = checked?.missing || items.filter(item => !item.installed)

  return <IntegrationPanel title="内置默认项" subtitle={status?.items ? `版本 v${status.version} · ${installed}/${items.length} 已安装` : '启动时自动安装，不覆盖已有修改'} action={<Button icon="refresh" disabled={busy} onClick={onDetect}>{busy ? '检测中…' : '检测内置项'}</Button>}>
    <section className="runtime-tools-directory runtime-toolbox" aria-label="Docker 工具环境">
      <div className="runtime-tools-directory-info">
        <span><Icon name="box" size={16} /><strong>Docker 工具环境</strong></span>
        <code>hydrare-toolbox:local</code>
      </div>
      <div className="runtime-tools-directory-actions">
        <span className={`status-dot ${toolbox?.running ? 'dot-completed' : toolbox?.configured ? 'dot-idle' : ''}`} />
        <span className="field-hint">{toolbox?.running ? '运行中' : toolbox?.configured ? '已配置' : '未配置'}</span>
        <Button icon={toolbox?.configured ? 'play' : 'download'} disabled={!!toolboxBusy} onClick={() => void (toolbox?.configured ? startToolbox() : configureToolbox())}>{toolboxBusy === 'configure' ? '配置中…' : toolboxBusy === 'start' ? '启动中…' : toolbox?.configured ? '一键启动 + 环境检测' : '首次自动配置'}</Button>
      </div>
      {toolboxNotice && <p className="runtime-tools-directory-notice" role="status">{toolboxNotice}</p>}
    </section>
    <div className="runtime-environment-summary" aria-label="反编译链">
      <span className={`square-icon ${toolbox?.running ? 'teal' : 'amber'}`}><Icon name="code" size={20} /></span>
      <div><strong>反编译链</strong><p>jadx 源码 → apktool 资源 → dexdump 校验 → AI 检索</p></div>
      <span className={toolbox?.running ? 'live-tag' : 'type-tag'}>{toolbox?.running ? '就绪' : toolbox?.configured ? '已配置' : '待配置'}</span>
    </div>
    {current && <section className="defaults-progress" aria-label="默认项检测安装过程"><p role="status" aria-live="polite"><strong>{current.message}</strong></p>{current.total > 0 && <><progress aria-label="默认项处理进度" max={current.total} value={current.completed} /><span>{current.completed} / {current.total}{current.phase === 'installing' ? ' 项已核对，等待事务提交' : ''}</span></>}<details className="ui-log-disclosure" open={busy || current.phase === 'failed'}><summary>检测过程<Icon name="chevron" size={13} /></summary><ol>{progress.slice(-8).map((item, index) => <li key={`${item.key || item.phase}-${index}`}><span>{item.at ? beijingTime(item.at, 'time') : ''}</span> {item.message}</li>)}</ol></details></section>}
    {missing.length > 0 && <section className="defaults-missing" aria-label="缺失项清单"><h3>缺失项清单</h3><p>本次发现 {missing.length} 个内置缺项：</p><ul>{missing.map(item => <li key={`${item.kind}/${item.id}`}><strong>{item.name}</strong> <code>{item.id}</code> · {items.some(saved => saved.id === item.id && saved.kind === item.kind && saved.installed) ? '已补齐' : '待补齐'}</li>)}</ul></section>}
    <div className="runtime-capability-stats">{[{ label: '总览 Agent', value: items.filter(i => i.kind === 'agents' && i.role === 'orchestrator').length, icon: 'route' }, { label: '专家 Agent', value: items.filter(i => i.kind === 'agents' && i.role !== 'orchestrator').length, icon: 'shield' }, { label: 'Skill 技能', value: items.filter(i => i.kind === 'skills').length, icon: 'book' }, { label: 'MCP 工具', value: items.filter(i => i.kind === 'mcp').length, icon: 'link' }].map(s => <div key={s.label}><Icon name={s.icon} size={17} /><span>{s.label}</span><strong>{s.value}</strong></div>)}</div>
    {!!status?.warnings?.length && <div className="runtime-warnings">{status.warnings.map(w => <p key={w}><Icon name="info" size={14} /><span>{w}</span></p>)}</div>}
    <div className="defaults-groups">{groups.map(([kind, label, icon]) => { const group = items.filter(i => i.kind === kind); return <section key={kind} className="defaults-group" aria-label={label}><button className="defaults-group-toggle" type="button" aria-expanded={!!expanded[kind]} aria-controls={`defaults-${kind}`} onClick={() => setExpanded({ ...expanded, [kind]: !expanded[kind] })}><Icon name={icon} size={18} /><strong>{label}</strong><span>{group.filter(i => i.installed).length}/{group.length} 已安装</span><Icon name="chevron" size={15} /></button><div id={`defaults-${kind}`} hidden={!expanded[kind]} className={`defaults-group-items defaults-${kind}`}>{group.map(item => <article className={`defaults-item ${item.installed ? '' : 'missing'}`} key={item.id}><div className="defaults-item-main"><span className={`square-icon ${item.role === 'orchestrator' ? 'blue' : 'teal'}`}><Icon name={item.role === 'orchestrator' ? 'route' : icon} size={17} /></span><div><strong>{item.name}</strong><code>{item.id}</code></div><span className={`default-state ${!item.installed ? 'state-missing' : !item.enabled ? 'state-disabled' : 'state-installed'}`}>{stateLabel(item)}</span></div><div className="defaults-item-meta">{kind === 'agents' && <span className="type-tag">{item.role === 'orchestrator' ? '总览' : '专家'}</span>}{item.optional && <span className="type-tag">可选</span>}<Button type="button" disabled={!item.installed || busy} onClick={() => onEdit(kind, item.id)}>配置</Button></div>{kind === 'agents' && <p className="field-hint">{item.id === 'guard-auditor' ? '任务内隔离只读审计，无目标操作权限' : item.subagent_only ? '任务过程中的研究子 Agent，由主 Agent 按需调度' : 'AI 按需选择子 Agent、Skill 与 MCP'}</p>}{item.note && <p className="field-hint">{item.note}</p>}</article>)}{!group.length && <p className="quiet-empty">暂无默认项。</p>}</div></section> })}</div>
  </IntegrationPanel>
}
