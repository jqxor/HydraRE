import { useMemo, useState } from 'react'
import { Icon } from './Icon'
import { IntegrationEmpty, IntegrationHeading } from './IntegrationUI'
import { ValidationBadge } from './OverviewPage'
import OutcomeFindingReport from './OutcomeFindingReport'
import { beijingTime } from './time'
import { taskDisplayStatus } from './taskStatus'
import { taskPlatformLabel } from './taskPlatform'
import type { Project, Task } from './types'
import {
  buildOutcomeReport, downloadOutcomeMarkdown, outcomeAttempts, outcomeEvidence, outcomeExcerpt,
  outcomeFindingProse, outcomeModuleLabel, outcomeSeverityLabels, outcomeSeverityOrder, outcomeTaskStatusLabels,
  outcomeVerdictLabels, type OutcomeFinding, type OutcomeTask,
} from './outcomes'
import './outcomes.css'

const number = (value: number) => (value || 0).toLocaleString('zh-CN')

function OutcomeFindingCard({ item, row, onOpenFinding }: { item: OutcomeTask; row: OutcomeFinding; onOpenFinding: (taskId: string, findingId: string) => void }) {
  const { task } = item
  const f = row.finding
  const attempts = outcomeAttempts(task, f)
  const evidence = outcomeEvidence(task, f)
  const prose = outcomeFindingProse(task, f)
  const [collapsed, setCollapsed] = useState(false)
  return <article className={`outcome-finding outcome-severity-${f.severity} ${collapsed ? 'is-collapsed' : ''}`}>
    <div className="outcome-finding-head">
      <span className={`severity severity-${f.severity}`}>{outcomeSeverityLabels[f.severity] || f.severity}</span>
      <h3>{f.title || '未命名漏洞'}</h3>
      <ValidationBadge status={row.dynamic}/>
      <button type="button" className="outcome-finding-toggle" aria-expanded={!collapsed} title={collapsed ? '展开漏洞内容' : '收起漏洞内容'} onClick={() => setCollapsed(value => !value)}><span>{collapsed ? '展开' : '收起'}</span><Icon name="chevron" size={13}/></button>
    </div>
    {!collapsed && <>
      <p className="outcome-finding-summary">{outcomeExcerpt(prose, 280)}</p>
      <div className="outcome-finding-meta">
        <span>{f.category || outcomeModuleLabel(f.module)}</span>
        <span>判定：{outcomeVerdictLabels[f.verdict] || f.verdict || '未记录'}</span>
        <span>证据 {evidence.length} 条</span>
        {attempts.length > 0 && <span>验证记录 {attempts.length} 条</span>}
        {f.disposition === 'fixed' && <span>复测已修复</span>}
      </div>
      <button type="button" className="outcome-detail-open" onClick={() => onOpenFinding(task.id, f.id)}>查看漏洞详细<Icon name="arrow" size={14}/></button>
    </>}
  </article>
}

export default function OutcomesPage({ tasks, projects, onOpenTask, selection = '', onNavigate = () => {} }: {
  tasks: Task[]
  projects: Project[]
  onOpenTask: (projectId: string, taskId: string) => void
  selection?: string
  onNavigate?: (path: string) => void
}) {
  const [query, setQuery] = useState('')
  const [project, setProject] = useState('')
  const [severity, setSeverity] = useState('')
  const [onlyFindings, setOnlyFindings] = useState(false)
  const report = useMemo(() => buildOutcomeReport(tasks, projects), [tasks, projects])
  const projectOptions = useMemo(() => {
    const seen = new Map<string, string>()
    for (const project of projects) seen.set(project.id, project.name)
    for (const item of report.items) if (!seen.has(item.task.project_id)) seen.set(item.task.project_id, item.projectName)
    return [...seen.entries()].map(([id, name]) => ({ id, name }))
  }, [projects, report])
  const filtered = useMemo(() => {
    const needle = query.trim().toLowerCase()
    return report.items.filter(item => {
      if (project && item.task.project_id !== project) return false
      if (onlyFindings && item.total === 0) return false
      if (severity && !item.findings.some(row => row.finding.severity === severity)) return false
      if (needle) {
        const haystack = [
          item.task.name, item.task.goal, item.projectName,
          ...item.findings.flatMap(row => [row.finding.title, row.finding.description, row.finding.category, row.finding.analysis?.cause, row.finding.analysis?.impact]),
        ].join(' ').toLowerCase()
        if (!haystack.includes(needle)) return false
      }
      return true
    })
  }, [report, project, severity, onlyFindings, query])
  const filtersActive = !!(query || project || severity || onlyFindings)
  function reset() { setQuery(''); setProject(''); setSeverity(''); setOnlyFindings(false) }
  const metrics = [
    ['任务总数', report.tasks], ['有成果任务', report.tasksWithFindings], ['漏洞发现', report.findings], ['已动态验证', report.dynamicTested],
    ['严重', report.severity.critical], ['高危', report.severity.high], ['中危', report.severity.medium], ['低危', report.severity.low],
  ] as const

  if (selection) {
    const [taskId, findingId] = selection.split('/')
    const item = report.items.find(entry => entry.task.id === taskId)
    const row = item?.findings.find(entry => entry.finding.id === findingId)
    if (item && row) return <OutcomeFindingReport item={item} row={row} onBack={() => onNavigate('')} onOpenTask={onOpenTask}/>
    return <div className="outcome-report-missing">
      <IntegrationEmpty icon="file" title="未找到该漏洞报告">该漏洞可能已被删除，或任务记录已更新。</IntegrationEmpty>
      <button type="button" className="button" onClick={() => onNavigate('')}><Icon name="chevron" size={14}/> 返回成果总结</button>
    </div>
  }

  return <>
    <IntegrationHeading eyebrow="OUTCOME SUMMARY" title="成果总结" description="按任务汇总分析成果、漏洞数量与详细发现；内容来自各任务已登记的发现、验证记录和证据。"/>
    <div className="outcome-stats" aria-label="成果统计">
      {metrics.map(([label, value]) => <div key={label} className={label === '漏洞发现' ? 'outcome-stat-total' : ''}><span>{label}</span><strong>{number(value)}</strong></div>)}
    </div>
    {report.simulated > 0 && <p className="outcome-note">另有 {number(report.simulated)} 条模拟发现，单独统计，不计入漏洞发现。</p>}
    <section className="outcome-toolbar panel" aria-label="成果筛选">
      <div className="search-input"><Icon name="search" size={16}/><input aria-label="搜索成果" placeholder="搜索任务、项目、漏洞标题或描述" value={query} onChange={event => setQuery(event.target.value)}/></div>
      <label>项目<select aria-label="成果项目筛选" value={project} onChange={event => setProject(event.target.value)}><option value="">全部项目</option>{projectOptions.map(option => <option key={option.id} value={option.id}>{option.name}</option>)}</select></label>
      <label>严重等级<select aria-label="成果等级筛选" value={severity} onChange={event => setSeverity(event.target.value)}><option value="">全部等级</option>{outcomeSeverityOrder.map(level => <option key={level} value={level}>{outcomeSeverityLabels[level]}</option>)}</select></label>
      <label className="outcome-check"><input type="checkbox" checked={onlyFindings} onChange={event => setOnlyFindings(event.target.checked)}/>仅有漏洞发现</label>
      {filtersActive && <button type="button" className="inline-link outcome-reset" onClick={reset}>重置筛选</button>}
      <span className="outcome-filter-count">显示 {filtered.length} / {report.tasks} 个任务</span>
    </section>
    {filtered.length ? <div className="outcome-list">{filtered.map(item => {
      const { task } = item
      const visibleFindings = severity ? item.findings.filter(row => row.finding.severity === severity) : item.findings
      return <article className="outcome-task" key={task.id}>
        <header className="outcome-task-head">
          <div className="outcome-task-main">
            <div className="outcome-task-kicker"><span>{item.projectName}</span><span>·</span><span>{outcomeModuleLabel(task.module)}</span><span>·</span><span>{taskPlatformLabel(task.platform)}</span></div>
            <h2><button type="button" className="outcome-task-name" onClick={() => onOpenTask(task.project_id, task.id)}>{task.name}</button></h2>
            <p className="outcome-task-goal" title={task.goal}>{outcomeExcerpt(task.goal, 240) || '未填写任务目标'}</p>
            {task.module==='ctf'&&<p className="outcome-task-goal"><strong>Flag：</strong>{task.flag?<code>{task.flag}</code>:'尚未获取'}</p>}
          </div>
          <div className="outcome-task-side">
            <div className="outcome-task-tags"><span className="type-tag">{outcomeTaskStatusLabels[taskDisplayStatus(task)] || task.status}</span><span className="outcome-time">更新于 {beijingTime(item.updatedAt, 'short')}</span></div>
            <div className="outcome-task-actions">
              <button type="button" className="button" onClick={() => downloadOutcomeMarkdown(item)}><Icon name="download" size={15}/> 导出 Markdown</button>
              <button type="button" className="button" onClick={() => onOpenTask(task.project_id, task.id)}><Icon name="arrow" size={15}/> 查看任务</button>
            </div>
          </div>
        </header>
        <div className="outcome-task-stats">
          <div className="outcome-stat outcome-stat-total"><span>漏洞数</span><strong>{number(item.total)}</strong></div>
          {outcomeSeverityOrder.filter(level => level !== 'info').map(level => {
            const value = item.severity[level]
            return <div key={level} className={`outcome-stat outcome-stat-severity outcome-stat-${level} ${value ? '' : 'outcome-stat-zero'}`}><span>{outcomeSeverityLabels[level]}</span><strong>{number(value)}</strong></div>
          })}
          <div className="outcome-stat"><span>已动态验证</span><strong>{number(item.dynamicTested)}</strong></div>
          <div className="outcome-stat"><span>已确认</span><strong>{number(item.confirmed)}</strong></div>
          <div className="outcome-stat"><span>证据</span><strong>{number(item.evidenceCount)}</strong></div>
          {item.simulated > 0 && <div className="outcome-stat outcome-stat-muted"><span>模拟发现</span><strong>{number(item.simulated)}</strong></div>}
          {item.observations > 0 && <div className="outcome-stat outcome-stat-muted"><span>信息观察</span><strong>{number(item.observations)}</strong></div>}
        </div>
        {visibleFindings.length
          ? <div className="outcome-findings" aria-label={`${task.name} 漏洞详情`}>{visibleFindings.map(row => <OutcomeFindingCard key={row.finding.id} item={item} row={row} onOpenFinding={(taskId, findingId) => onNavigate(`${taskId}/${findingId}`)}/>)}</div>
          : <p className="outcome-empty-line">{item.findings.length ? '当前等级筛选下没有匹配的漏洞。' : '本任务未登记漏洞发现。'}</p>}
      </article>
    })}</div> : <IntegrationEmpty icon="file" title={filtersActive ? '没有符合条件的成果' : '暂无任务成果'}>{filtersActive ? '调整项目、等级、关键词或筛选条件后重试。' : '创建并运行任务后，这里会按任务汇总漏洞数量与详细发现。'}</IntegrationEmpty>}
  </>
}
