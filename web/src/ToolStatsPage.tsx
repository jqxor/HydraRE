import { useEffect, useMemo, useState } from 'react'
import { api } from './api'
import { Icon } from './Icon'
import { beijingTime } from './time'
import './tool-stats.css'

type SkillStat = {
  id: string; name: string; uses: number; success: number; tasks: number
  last_used_at?: string; configured: boolean; enabled: boolean
}
type MCPToolStat = {
  tool: string; name: string; uses: number; success: number; tasks: number; last_used_at?: string
}
type MCPServerStat = {
  id: string; name: string; host?: boolean; configured: boolean; enabled: boolean
  uses: number; success: number; tasks: number; last_used_at?: string; tools: MCPToolStat[]
}
type RecentUse = {
  id: string; time: string; kind: string; name: string; server?: string; tool?: string
  task_id?: string; task_name?: string; module?: string; status: string; source?: string
}
export type ToolStats = {
  generated_at: string
  skill_total_uses: number; mcp_total_uses: number
  host_mcp_total_uses: number; external_mcp_total_uses: number
  skill_used: number; skill_configured: number
  mcp_used: number; mcp_configured: number
  skills: SkillStat[]; mcp_servers: MCPServerStat[]; recent: RecentUse[]
}

const empty: ToolStats = {
  generated_at: '', skill_total_uses: 0, mcp_total_uses: 0, host_mcp_total_uses: 0, external_mcp_total_uses: 0,
  skill_used: 0, skill_configured: 0, mcp_used: 0, mcp_configured: 0, skills: [], mcp_servers: [], recent: [],
}
const modules: Record<string, string> = { backend: '服务端', reverse: '客户端', both: '双方向', validation: '动态验证', ctf: 'CTF' }
const statuses: Record<string, string> = { success: '成功', failure: '失败', loaded: '已载入', completed: '已完成', running: '执行中', unknown: '未知' }
const sources: Record<string, string> = { skill_load: 'Skill 载入', native_skill_read: '原生读取', native_file_read: '文件读取', host_mcp: '宿主 MCP', mcp_call: '外部 MCP', native_mcp: '原生 MCP' }
const tabLabels = { skills: 'Skills', mcp: 'MCP 工具', recent: '最近调用' } as const
type Tab = keyof typeof tabLabels

function number(value: number) { return (value || 0).toLocaleString('zh-CN') }
function time(value?: string) { return value ? beijingTime(value, 'short') : '—' }

export default function ToolStatsPage() {
  const [data, setData] = useState<ToolStats>(empty)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [tab, setTab] = useState<Tab>('skills')
  const [query, setQuery] = useState('')
  const [refresh, setRefresh] = useState(0)

  useEffect(() => {
    let active = true
    setLoading(true)
    api<ToolStats>('/api/tool-stats')
      .then(value => {
        if (!active) return
        setData({ ...empty, ...value, skills: value.skills || [], mcp_servers: value.mcp_servers || [], recent: value.recent || [] })
        setError('')
      })
      .catch(reason => { if (active) setError(reason instanceof Error ? reason.message : '工具统计暂不可用') })
      .finally(() => { if (active) setLoading(false) })
    return () => { active = false }
  }, [refresh])

  const search = query.trim().toLowerCase()
  const skills = useMemo(() => data.skills.filter(item => !search || `${item.id} ${item.name}`.toLowerCase().includes(search)), [data.skills, search])
  const servers = useMemo(() => data.mcp_servers.map(server => ({
    ...server,
    tools: (server.tools || []).filter(tool => !search || `${server.id} ${server.name} ${tool.tool} ${tool.name}`.toLowerCase().includes(search)),
  })).filter(server => !search || `${server.id} ${server.name}`.toLowerCase().includes(search) || server.tools.length > 0), [data.mcp_servers, search])
  const recent = useMemo(() => data.recent.filter(item => !search || `${item.name} ${item.server || ''} ${item.tool || ''} ${item.task_name || ''} ${item.task_id || ''}`.toLowerCase().includes(search)), [data.recent, search])

  return <div className="tool-stats-page">
    <div className="page-heading">
      <div>
        <div className="eyebrow">TOOL STATS</div>
        <h1>工具统计</h1>
        <p>按真实运行记录统计 Skills 使用次数与 MCP 调用次数，并列出工具目录中的启用项、调用分布与最近记录。</p>
      </div>
      <div className="page-actions">
        <button type="button" className="button" disabled={loading} onClick={() => setRefresh(value => value + 1)}><Icon name="refresh" size={17}/> 刷新统计</button>
      </div>
    </div>

    {error && <div className="error-banner" role="alert"><Icon name="info"/><div><strong>工具统计加载失败</strong><span>{error}</span></div><button type="button" className="button" onClick={() => setRefresh(value => value + 1)}>重试</button></div>}

    <section className="tool-stats-summary" aria-label="工具使用汇总">
      <div className="tool-stats-card tool-stats-card-primary">
        <span>Skills 使用次数</span>
        <strong>{number(data.skill_total_uses)}</strong>
        <small>已使用 {number(data.skill_used)} 个 · 工具目录配置 {number(data.skill_configured)} 个</small>
      </div>
      <div className="tool-stats-card">
        <span>MCP 使用次数</span>
        <strong>{number(data.mcp_total_uses)}</strong>
        <small>宿主 {number(data.host_mcp_total_uses)} 次 · 外部 MCP {number(data.external_mcp_total_uses)} 次</small>
      </div>
      <div className="tool-stats-card">
        <span>已使用 Skills</span>
        <strong>{number(data.skill_used)}</strong>
        <small>目录内 Skill {number(data.skill_configured)} 个</small>
      </div>
      <div className="tool-stats-card">
        <span>已使用外部 MCP</span>
        <strong>{number(data.mcp_used)}</strong>
        <small>目录内外部 MCP 服务 {number(data.mcp_configured)} 个</small>
      </div>
    </section>

    <section className="tool-stats-panel" aria-label="工具统计目录">
      <div className="tool-stats-toolbar">
        <div className="tool-stats-tabs" role="tablist" aria-label="工具统计视图">
          {(Object.keys(tabLabels) as Tab[]).map(value => <button
            key={value}
            type="button"
            role="tab"
            aria-selected={tab === value}
            className={tab === value ? 'selected' : ''}
            onClick={() => setTab(value)}
          >{tabLabels[value]}
            {value === 'skills' ? ` ${data.skills.length}` : value === 'mcp' ? ` ${data.mcp_servers.length}` : ` ${data.recent.length}`}
          </button>)}
        </div>
        <div className="search-input tool-stats-search"><Icon name="search" size={16}/><input aria-label="筛选工具名称或任务" placeholder="筛选工具名称、ID 或任务" value={query} onChange={event => setQuery(event.target.value)}/></div>
      </div>

      {loading && !data.generated_at ? <div className="integration-loading" role="status"><span className="loader small-loader"/>正在统计工具使用记录…</div> : <>
        {tab === 'skills' && <div className="table-scroll tool-stats-table-wrap">
          <table className="tool-stats-table" aria-label="Skills 使用统计">
            <thead><tr><th>Skill</th><th>目录状态</th><th>使用次数</th><th>涉及任务</th><th>最近使用</th></tr></thead>
            <tbody>
              {skills.map(item => <tr key={item.id}>
                <td><strong>{item.name || item.id}</strong><code>{item.id}</code></td>
                <td>{item.configured ? <span className={`type-tag ${item.enabled ? '' : 'tool-stats-disabled'}`}>{item.enabled ? '已启用' : '已停用'}</span> : <span className="type-tag tool-stats-unconfigured">未配置</span>}</td>
                <td><strong className={item.uses ? 'tool-stats-count' : 'tool-stats-zero'}>{number(item.uses)}</strong></td>
                <td>{number(item.tasks)}</td>
                <td>{time(item.last_used_at)}</td>
              </tr>)}
            </tbody>
          </table>
          {!skills.length && <p className="muted tool-stats-empty">{search ? '没有匹配筛选条件的 Skill。' : '工具目录暂无 Skill。'}</p>}
        </div>}

        {tab === 'mcp' && <div className="tool-stats-servers">
          {servers.map(server => <article className="tool-stats-server" key={server.id} aria-label={`MCP 服务 ${server.name || server.id}`}>
            <header className="tool-stats-server-head">
              <div className="tool-stats-server-title">
                <span className={`square-icon ${server.host ? 'blue' : 'teal'}`}><Icon name="link" size={17}/></span>
                <div><strong>{server.name || server.id}</strong><code>{server.id}</code></div>
                <span className="type-tag">{server.host ? '宿主 MCP' : '外部 MCP'}</span>
                {!server.host && <span className={`type-tag ${server.enabled ? '' : 'tool-stats-disabled'}`}>{server.configured ? (server.enabled ? '已启用' : '已停用') : '未配置'}</span>}
              </div>
              <div className="tool-stats-server-metrics">
                <span>使用 <strong>{number(server.uses)}</strong> 次</span>
                <span>成功 <strong>{number(server.success)}</strong></span>
                <span>涉及任务 <strong>{number(server.tasks)}</strong></span>
                <span>最近 <strong>{time(server.last_used_at)}</strong></span>
              </div>
            </header>
            {server.tools.length > 0 ? <div className="table-scroll tool-stats-table-wrap tool-stats-subtable">
              <table className="tool-stats-table" aria-label={`${server.name || server.id} 工具使用统计`}>
                <thead><tr><th>工具</th><th>使用次数</th><th>成功</th><th>涉及任务</th><th>最近使用</th></tr></thead>
                <tbody>{server.tools.map(tool => <tr key={tool.tool}>
                  <td><strong>{tool.name || tool.tool}</strong>{tool.name && tool.name !== tool.tool && <code>{tool.tool}</code>}</td>
                  <td><strong className="tool-stats-count">{number(tool.uses)}</strong></td>
                  <td>{number(tool.success)}</td>
                  <td>{number(tool.tasks)}</td>
                  <td>{time(tool.last_used_at)}</td>
                </tr>)}</tbody>
              </table>
            </div> : <p className="muted tool-stats-empty">{search ? '没有匹配筛选条件的工具。' : '尚未调用该服务下的工具。'}</p>}
          </article>)}
          {!servers.length && <p className="muted tool-stats-empty">{search ? '没有匹配筛选条件的 MCP 服务。' : '工具目录暂无 MCP 服务。'}</p>}
        </div>}

        {tab === 'recent' && <div className="table-scroll tool-stats-table-wrap">
          <table className="tool-stats-table" aria-label="最近工具调用记录">
            <thead><tr><th>时间</th><th>类型</th><th>工具</th><th>任务</th><th>模块</th><th>状态</th><th>来源</th></tr></thead>
            <tbody>
              {recent.map(item => <tr key={item.id}>
                <td>{time(item.time)}</td>
                <td><span className="type-tag">{item.kind === 'skill' ? 'Skill' : 'MCP'}</span></td>
                <td><strong>{item.name || item.tool}</strong>{item.server && <code>{item.server}{item.tool ? ` / ${item.tool}` : ''}</code>}</td>
                <td title={item.task_id || ''}>{item.task_name || item.task_id || '—'}</td>
                <td>{modules[item.module || ''] || item.module || '—'}</td>
                <td><span className={`tool-stats-status status-${item.status}`}>{statuses[item.status] || item.status}</span></td>
                <td>{sources[item.source || ''] || item.source || '—'}</td>
              </tr>)}
            </tbody>
          </table>
          {!recent.length && <p className="muted tool-stats-empty">{search ? '没有匹配筛选条件的调用记录。' : '暂无工具调用记录。'}</p>}
        </div>}
      </>}
      <footer className="tool-stats-footer">统计数据来自本地任务真实运行记录；历史记录从任务轨迹与调用审计回填。仅统计 Skill 载入/读取与 MCP 工具调用，不把可用目录项当作已使用。{data.generated_at && ` 更新于 ${beijingTime(data.generated_at, 'short')}。`}</footer>
    </section>
  </div>
}
