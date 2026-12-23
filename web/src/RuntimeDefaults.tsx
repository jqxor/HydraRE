import { useState } from 'react'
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
  progress = [],
}: {
  status?: DefaultsStatus
  busy: boolean
  onDetect: () => void
  onEdit: (kind: 'agents' | 'skills' | 'mcp', id: string) => void
  onStatusChange?: (status: DefaultsStatus) => void
  progress?: DefaultsProgress[]
}) {
  const [expanded, setExpanded] = useState<Record<string, boolean>>({ agents: false, skills: false, mcp: false })
  const [toolboxNotice, setToolboxNotice] = useState('')

  async function copyToolboxCommand() {
    try {
      await navigator.clipboard.writeText('docker compose -f docker/toolbox/compose.yml run --rm toolbox "jadx --version"')
      setToolboxNotice('Docker 启动命令已复制')
    } catch {
      setToolboxNotice('未能复制，请手动选择命令。')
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
        <p>安全工具统一在 Docker 容器中运行，不安装到 HydraRe 数据目录，也不写入系统 PATH。工具缓存保存在 <code>hydrare-tool-cache</code> volume。</p>
        <p>启动示例 <code>docker/toolbox/run.ps1 "jadx --version"</code>；容器内包含 jadx、Frida、nmap、nuclei、ffuf、ADB 与 tcpdump。</p>
      </div>
      <div className="runtime-tools-directory-actions">
        <Button icon="copy" onClick={() => void copyToolboxCommand()}>复制启动命令</Button>
      </div>
      {toolboxNotice && <p className="runtime-tools-directory-notice" role="status">{toolboxNotice}</p>}
    </section>
    {current && <section className="defaults-progress" aria-label="默认项检测安装过程"><p role="status" aria-live="polite"><strong>{current.message}</strong></p>{current.total > 0 && <><progress aria-label="默认项处理进度" max={current.total} value={current.completed} /><span>{current.completed} / {current.total}{current.phase === 'installing' ? ' 项已核对，等待事务提交' : ''}</span></>}<details className="ui-log-disclosure" open={busy || current.phase === 'failed'}><summary>检测过程<Icon name="chevron" size={13} /></summary><ol>{progress.slice(-8).map((item, index) => <li key={`${item.key || item.phase}-${index}`}><span>{item.at ? beijingTime(item.at, 'time') : ''}</span> {item.message}</li>)}</ol></details></section>}
    {missing.length > 0 && <section className="defaults-missing" aria-label="缺失项清单"><h3>缺失项清单</h3><p>本次发现 {missing.length} 个内置缺项：</p><ul>{missing.map(item => <li key={`${item.kind}/${item.id}`}><strong>{item.name}</strong> <code>{item.id}</code> · {items.some(saved => saved.id === item.id && saved.kind === item.kind && saved.installed) ? '已补齐' : '待补齐'}</li>)}</ul></section>}
    <div className="runtime-capability-stats">{[{ label: '总览 Agent', value: items.filter(i => i.kind === 'agents' && i.role === 'orchestrator').length, icon: 'route' }, { label: '专家 Agent', value: items.filter(i => i.kind === 'agents' && i.role !== 'orchestrator').length, icon: 'shield' }, { label: 'Skill 技能', value: items.filter(i => i.kind === 'skills').length, icon: 'book' }, { label: 'MCP 工具', value: items.filter(i => i.kind === 'mcp').length, icon: 'link' }].map(s => <div key={s.label}><Icon name={s.icon} size={17} /><span>{s.label}</span><strong>{s.value}</strong></div>)}</div>
    <div className="runtime-environment-summary"><span className={`square-icon ${status?.jadx_cli_ready ? 'teal' : 'amber'}`}><Icon name="code" size={20} /></span><div><strong>{status?.jadx_cli_ready ? 'JADX CLI 已就绪' : 'JADX CLI 待配置'}</strong><p>直接反编译到任务目录，再由 AI 检索源码与调用。</p></div><span className={status?.jadx_cli_ready ? 'live-tag' : 'type-tag'}>{status?.jadx_cli_ready ? '可用' : '待配置'}</span></div>

    <details className="runtime-environment-details"><summary><span><Icon name="settings" size={15} />工具链详情</span><Icon name="chevron" size={14} /></summary><div className="runtime-tool-grid">{status?.toolchain?.tools?.map(tool => <div key={tool.id}><span className={`status-dot ${tool.available ? 'dot-completed' : ''}`} /><strong>{tool.name}</strong><span className={tool.available ? 'live-tag' : 'type-tag'}>{tool.available ? '已检测' : '未找到'}</span>{tool.path && <code>{tool.path}</code>}</div>)}</div>{status?.toolchain?.java_home && <p className="runtime-env-path">JAVA_HOME <code>{status.toolchain.java_home}</code></p>}</details>
    {!!status?.warnings?.length && <div className="runtime-warnings">{status.warnings.map(w => <p key={w}><Icon name="info" size={14} /><span>{w}</span></p>)}</div>}
    <div className="defaults-groups">{groups.map(([kind, label, icon]) => { const group = items.filter(i => i.kind === kind); return <section key={kind} className="defaults-group" aria-label={label}><button className="defaults-group-toggle" type="button" aria-expanded={!!expanded[kind]} aria-controls={`defaults-${kind}`} onClick={() => setExpanded({ ...expanded, [kind]: !expanded[kind] })}><Icon name={icon} size={18} /><strong>{label}</strong><span>{group.filter(i => i.installed).length}/{group.length} 已安装</span><Icon name="chevron" size={15} /></button><div id={`defaults-${kind}`} hidden={!expanded[kind]} className={`defaults-group-items defaults-${kind}`}>{group.map(item => <article className={`defaults-item ${item.installed ? '' : 'missing'}`} key={item.id}><div className="defaults-item-main"><span className={`square-icon ${item.role === 'orchestrator' ? 'blue' : 'teal'}`}><Icon name={item.role === 'orchestrator' ? 'route' : icon} size={17} /></span><div><strong>{item.name}</strong><code>{item.id}</code></div><span className={`default-state ${!item.installed ? 'state-missing' : !item.enabled ? 'state-disabled' : 'state-installed'}`}>{stateLabel(item)}</span></div><div className="defaults-item-meta">{kind === 'agents' && <span className="type-tag">{item.role === 'orchestrator' ? '总览' : '专家'}</span>}{item.optional && <span className="type-tag">可选</span>}<Button type="button" disabled={!item.installed || busy} onClick={() => onEdit(kind, item.id)}>配置</Button></div>{kind === 'agents' && <p className="field-hint">{item.id === 'guard-auditor' ? '任务内隔离只读审计，无目标操作权限' : item.subagent_only ? '任务过程中的研究子 Agent，由主 Agent 按需调度' : 'AI 按需选择子 Agent、Skill 与 MCP'}</p>}{item.note && <p className="field-hint">{item.note}</p>}</article>)}{!group.length && <p className="quiet-empty">暂无默认项。</p>}</div></section> })}</div>
  </IntegrationPanel>
}
