import type { Evidence, Finding, Project, Task, ValidationAttempt } from './types'
import { beijingTime } from './time'
import { findingOutcomeText, plainHumanText } from './taskOutcome'

export type OutcomeDynamicStatus = 'pending' | 'blocked' | 'performed' | 'verified' | 'not_reproduced' | 'simulated'
export type OutcomeFinding = { finding: Finding; dynamic: OutcomeDynamicStatus }
export type OutcomeSeverity = Record<'critical' | 'high' | 'medium' | 'low' | 'info', number>

export type OutcomeTask = {
  task: Task
  projectName: string
  findings: OutcomeFinding[]
  total: number
  confirmed: number
  dynamicTested: number
  pending: number
  simulated: number
  observations: number
  severity: OutcomeSeverity
  evidenceCount: number
  updatedAt: string
}

export type OutcomeReport = {
  projects: number
  tasks: number
  tasksWithFindings: number
  findings: number
  confirmed: number
  dynamicTested: number
  pending: number
  simulated: number
  severity: OutcomeSeverity
  evidence: number
  items: OutcomeTask[]
}

export const outcomeSeverityLabels: Record<string, string> = { critical: '严重', high: '高危', medium: '中危', low: '低危', info: '信息' }
export const outcomeSeverityOrder = ['critical', 'high', 'medium', 'low', 'info'] as const
export const outcomeDynamicLabels: Record<OutcomeDynamicStatus, string> = {
  pending: '待动态验证',
  blocked: '验证受阻',
  performed: '已动态验证 · 待复核',
  verified: '动态验证通过',
  not_reproduced: '动态验证未复现',
  simulated: '模拟验证',
}
export const outcomeTaskStatusLabels: Record<string, string> = {
  draft: '待启动', queued: '排队中', running: '执行中', paused: '已暂停', waiting_user: '等待人工条件',
  needs_evidence: '等待补证', waiting_device: '等待设备准备', completed: '已完成', failed: '执行失败',
  cancelled: '已取消', blocked: '执行结束 · 验证存在阻塞', deleting: '删除未完成',
}
export const outcomeVerdictLabels: Record<string, string> = {
  verified_dynamic: '动态验证确认', verified_simulation: '模拟验证通过', unverified: '未验证',
  not_reproduced: '未复现', candidate: '待发布', published: '已发布', blocked: '验证受阻',
}
const outcomeModuleLabels: Record<string, string> = { backend: '服务端', reverse: '客户端', both: '双方向', validation: '动态验证', ctf: 'CTF' }

export function outcomeModuleLabel(value?: string) {
  return outcomeModuleLabels[value || ''] || value || '未分类'
}

// Same evidence-linked semantics as the Go overview endpoint: an assertion only
// counts as dynamically tested when its referenced evidence exists and is not
// simulation evidence.
export function outcomeDynamicStatus(task: Task, finding: Finding): OutcomeDynamicStatus {
  if (task.mode === 'simulation' || finding.verdict === 'verified_simulation') return 'simulated'
  const validation = finding.dynamic_validation
  if (!validation) return 'pending'
  if (validation.status === 'blocked') return 'blocked'
  if (!validation.detail) return 'pending'
  const linked = (validation.evidence_ids || []).some(ref => (task.evidence || []).some(evidence => evidence.id === ref && evidence.kind !== 'simulation'))
  if (!linked) return 'pending'
  if (validation.status === 'performed' || validation.status === 'verified' || validation.status === 'not_reproduced') return validation.status
  return 'pending'
}

export function outcomeSeverityRank(severity: string) {
  const index = (outcomeSeverityOrder as readonly string[]).indexOf(severity)
  return index < 0 ? outcomeSeverityOrder.length : index
}

export function buildOutcomeTask(task: Task, projects: Project[]): OutcomeTask {
  const projectName = projects.find(project => project.id === task.project_id)?.name || '来源项目已删除'
  const severity: OutcomeSeverity = { critical: 0, high: 0, medium: 0, low: 0, info: 0 }
  const findings: OutcomeFinding[] = (task.findings || [])
    .map(finding => ({ finding, dynamic: outcomeDynamicStatus(task, finding) }))
    .sort((a, b) => outcomeSeverityRank(a.finding.severity) - outcomeSeverityRank(b.finding.severity))
  let total = 0, confirmed = 0, dynamicTested = 0, pending = 0, simulated = 0, observations = 0
  for (const item of findings) {
    if (item.dynamic === 'simulated') { simulated++; continue }
    if (item.finding.severity === 'info') { observations++; continue }
    total++
    if (item.finding.severity in severity) severity[item.finding.severity as keyof OutcomeSeverity]++
    if (['performed', 'verified', 'not_reproduced'].includes(item.dynamic)) dynamicTested++
    else pending++
    if (item.dynamic === 'verified' && item.finding.verdict === 'verified_dynamic') confirmed++
  }
  return {
    task, projectName, findings, total, confirmed, dynamicTested, pending, simulated, observations, severity,
    evidenceCount: (task.evidence || []).length,
    updatedAt: task.updated_at || task.created_at || '',
  }
}

export function buildOutcomeReport(tasks: Task[], projects: Project[]): OutcomeReport {
  const active = tasks.filter(task => task.status !== 'cancelled')
  const items = active.map(task => buildOutcomeTask(task, projects))
    .sort((a, b) => (Date.parse(b.updatedAt) || 0) - (Date.parse(a.updatedAt) || 0))
  const severity: OutcomeSeverity = { critical: 0, high: 0, medium: 0, low: 0, info: 0 }
  const report: OutcomeReport = {
    projects: new Set(active.map(task => task.project_id).filter(Boolean)).size,
    tasks: items.length, tasksWithFindings: 0, findings: 0, confirmed: 0, dynamicTested: 0, pending: 0,
    simulated: 0, severity, evidence: 0, items,
  }
  for (const item of items) {
    if (item.total > 0) report.tasksWithFindings++
    report.findings += item.total
    report.confirmed += item.confirmed
    report.dynamicTested += item.dynamicTested
    report.pending += item.pending
    report.simulated += item.simulated
    report.evidence += item.evidenceCount
    for (const level of outcomeSeverityOrder) severity[level] += item.severity[level]
  }
  return report
}

export function outcomeEvidence(task: Task, finding: Finding): Evidence[] {
  const ids = new Set<string>([
    ...(finding.evidence_ids || []),
    ...((finding.dynamic_validation?.evidence_ids) || []),
  ])
  for (const attempt of outcomeAttempts(task, finding)) for (const ref of attempt.evidence_ids || []) ids.add(ref)
  return (task.evidence || []).filter(evidence => ids.has(evidence.id))
}

export function outcomeAttempts(task: Task, finding: Finding): ValidationAttempt[] {
  return (task.validation_attempts || []).filter(attempt => attempt.finding_id === finding.id)
}

export function outcomeFindingProse(task: Task, finding: Finding) {
  return findingOutcomeText(task, finding) || plainHumanText(finding.description || '', 0) || '尚无影响说明'
}

export function outcomeExcerpt(raw: string | undefined, max = 1200) {
  const text = (raw || '').trim()
  if (!text) return ''
  const chars = Array.from(text)
  return chars.length > max ? `${chars.slice(0, max).join('')}…` : text
}

function markdownText(raw: string | undefined, fallback = '未记录') {
  const text = (raw || '').trim()
  return text || fallback
}

function evidenceMarkdown(evidence: Evidence, limit = 1600) {
  const raw = (evidence.content || '').trim()
  const content = limit > 0 ? outcomeExcerpt(raw, limit) : raw
  const block = content ? `\n\n\`\`\`text\n${content}\n\`\`\`` : ''
  return `- **证据 \`${evidence.id}\`** · ${evidence.title || evidence.kind || '证据'}（${evidence.kind || '未分类'}）${block}`
}

function findingMarkdown(task: Task, item: OutcomeFinding, index: number) {
  const f = item.finding
  const sev = outcomeSeverityLabels[f.severity] || f.severity || '信息'
  const attempts = outcomeAttempts(task, f)
  const evidence = outcomeEvidence(task, f)
  const validation = f.dynamic_validation
  const repro: string[] = []
  if (validation?.detail) repro.push(`- **动态验证（${outcomeDynamicLabels[item.dynamic] || item.dynamic}）**：${validation.detail}`)
  for (const attempt of attempts) {
    repro.push(`- **验证记录 \`${attempt.id}\`**（${attempt.status || '未记录'}）：${markdownText(attempt.detail)}`)
  }
  if (evidence.length) repro.push(...evidence.map(evidenceMarkdown))
  const analysis = f.analysis
  return [
    `### ${index + 1}. [${String(f.severity || 'info').toUpperCase()}] ${f.title || '未命名漏洞'}`,
    '',
    `- **类别**：${markdownText(f.category, outcomeModuleLabel(f.module))}`,
    `- **严重等级**：${sev}（${f.severity || 'info'}）`,
    `- **状态**：${outcomeVerdictLabels[f.verdict] || f.verdict || '未记录'} · ${outcomeDynamicLabels[item.dynamic]}`,
    `- **模块**：${outcomeModuleLabel(f.module)}`,
    '',
    '#### 概述', '', markdownText(outcomeFindingProse(task, f)), '',
    '#### 利用条件', '', markdownText(f.acceptance), '',
    '#### 危害描述', '', markdownText(analysis?.impact), '',
    '#### 复现流程和 PoC', '', repro.length ? repro.join('\n\n') : '未记录验证过程或证据。', '',
    '#### 攻击原理', '', markdownText(analysis?.cause), '',
    '#### 修复建议', '', markdownText(analysis?.remediation), '',
  ].join('\n')
}

// Mirrors rekiller's report template (report/report.go + reporter prompt):
// task header, summary, then findings ordered by severity with the five report
// sections 概述 / 利用条件 / 危害描述 / 复现流程和 PoC / 攻击原理.
export function outcomeMarkdown(item: OutcomeTask, generatedAt = new Date()) {
  const { task } = item
  const counted = item.findings.filter(row => row.dynamic !== 'simulated' && row.finding.severity !== 'info')
  const lines = [
    `# 渗透测试报告 — ${task.name || '未命名任务'}`,
    '',
    `- **所属项目**：${item.projectName}`,
    `- **任务目标**：${task.goal || '（未指定）'}`,
    `- **任务状态**：${outcomeTaskStatusLabels[task.status] || task.status || '未记录'}`,
    `- **生成时间**：${beijingTime(generatedAt, 'full')}`,
    '',
    '## 摘要',
    '',
    `- 确认发现：**${item.total}** 个`,
    `- 严重等级：严重 ${item.severity.critical}、高危 ${item.severity.high}、中危 ${item.severity.medium}、低危 ${item.severity.low}`,
    `- 已动态验证：${item.dynamicTested} 个；已确认：${item.confirmed} 个；待验证或受阻：${item.pending} 个`,
    `- 模拟发现：${item.simulated} 条（单独统计）；信息观察：${item.observations} 条`,
    `- 证据记录：${item.evidenceCount} 条`,
    '',
    '## 发现',
    '',
  ]
  if (!counted.length) {
    lines.push('_本次未确认漏洞。_', '')
  } else {
    counted.forEach((row, index) => lines.push(findingMarkdown(task, row, index)))
  }
  return lines.join('\n')
}

export function downloadOutcomeMarkdown(item: OutcomeTask) {
  const blob = new Blob([outcomeMarkdown(item)], { type: 'text/markdown;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = `成果总结-${(item.task.name || item.task.id).replace(/[\\/:*?"<>|]+/g, '_')}.md`
  link.click()
  URL.revokeObjectURL(url)
}

export function outcomeFindingMarkdown(item: OutcomeTask, row: OutcomeFinding, generatedAt = new Date()) {
  const { task } = item
  const f = row.finding
  const sev = outcomeSeverityLabels[f.severity] || f.severity || '信息'
  const attempts = outcomeAttempts(task, f)
  const evidence = outcomeEvidence(task, f)
  const validation = f.dynamic_validation
  const repro: string[] = []
  if (validation?.detail) repro.push(`- **动态验证（${outcomeDynamicLabels[row.dynamic] || row.dynamic}）**：${validation.detail}`)
  for (const attempt of attempts) {
    repro.push(`- **验证记录 \`${attempt.id}\`**（${attempt.status || '未记录'}）：${markdownText(attempt.detail)}`)
  }
  const evidenceLines = evidence.map(record => evidenceMarkdown(record, 0))
  return [
    `# 漏洞报告 — ${f.title || '未命名漏洞'}`,
    '',
    `- **所属项目**：${item.projectName}`,
    `- **所属任务**：${task.name || '未命名任务'}（${task.id}）`,
    `- **漏洞 ID**：${f.id}`,
    `- **类别**：${markdownText(f.category, outcomeModuleLabel(f.module))}`,
    `- **风险等级**：${sev}（${f.severity || 'info'}）`,
    `- **状态**：${outcomeVerdictLabels[f.verdict] || f.verdict || '未记录'} · ${outcomeDynamicLabels[row.dynamic]}`,
    `- **模块**：${outcomeModuleLabel(f.module)}`,
    `- **生成时间**：${beijingTime(generatedAt, 'full')}`,
    '',
    '## 概述', '', markdownText(outcomeFindingProse(task, f)), '',
    '## 利用条件', '', markdownText(f.acceptance), '',
    '## 危害描述', '', markdownText(f.analysis?.impact), '',
    '## 复现流程和 PoC', '', repro.length ? repro.join('\n\n') : '未记录验证过程。', '',
    '## 关联证据记录', '', evidenceLines.length ? evidenceLines.join('\n\n') : '未关联证据记录。', '',
    '## 攻击原理', '', markdownText(f.analysis?.cause), '',
    '## 修复建议', '', markdownText(f.analysis?.remediation), '',
  ].join('\n')
}

export function downloadOutcomeFindingMarkdown(item: OutcomeTask, row: OutcomeFinding) {
  const title = row.finding.title || row.finding.id || '未命名漏洞'
  const blob = new Blob([outcomeFindingMarkdown(item, row)], { type: 'text/markdown;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = `漏洞报告-${title.replace(/[\\/:*?"<>|]+/g, '_')}.md`
  link.click()
  URL.revokeObjectURL(url)
}
