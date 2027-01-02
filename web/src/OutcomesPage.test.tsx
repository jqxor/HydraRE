import { fireEvent, render, screen, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import OutcomesPage from './OutcomesPage'
import { buildOutcomeReport, outcomeFindingMarkdown, outcomeMarkdown } from './outcomes'
import type { Project, Task } from './types'

const project: Project = { id: 'p1', name: '合成项目', description: '', scope: [], created_at: '2026-12-25T00:00:00Z' }
const task: Task = {
  id: 't1', project_id: 'p1', name: '合成客户端审计', module: 'reverse', platform: 'android', entry: 'sample:s1',
  goal: '验证本地 H5 入口', status: 'completed', mode: 'native', graph_version: 3, nodes: [], events: [],
  evidence: [
    { id: 'e1', title: 'H5 响应证据', kind: 'agent_dynamic', content: 'allow javascript: prefix', created_at: '2026-12-25T00:00:00Z' },
    { id: 'e2', title: '日志证据', kind: 'agent_dynamic', content: 'blocked detail', created_at: '2026-12-25T00:00:00Z' },
    { id: 'e3', title: '完整模型记录', kind: 'native', content: 'x'.repeat(1800) + '\nFULL-EVIDENCE-TAIL', created_at: '2026-12-25T00:00:00Z' },
  ],
  findings: [
    { id: 'f1', title: 'H5 门禁前缀绕过', severity: 'critical', verdict: 'verified_dynamic', category: 'WebView', module: 'reverse', description: 'H5 门禁放行危险协议', evidence_ids: ['e1', 'e3'], acceptance: '用户点击恶意链接', analysis: { cause: '前缀判断过宽', impact: '可执行任意 JS', remediation: '改用白名单' }, dynamic_validation: { status: 'verified', detail: '实测可执行', evidence_ids: ['e1'] } },
    { id: 'f2', title: '导出组件越权', severity: 'high', verdict: 'unverified', category: '组件', module: 'reverse', description: '导出组件缺少权限', evidence_ids: ['e2'], dynamic_validation: { status: 'performed', detail: '观察到越权响应', evidence_ids: ['e2'] } },
    { id: 'f3', title: '日志泄露', severity: 'low', verdict: 'unverified', category: '日志', module: 'reverse', description: '日志写入敏感字段', evidence_ids: [], dynamic_validation: { status: 'blocked', detail: '缺少账号', evidence_ids: [] } },
    { id: 'f4', title: '普通观察', severity: 'info', verdict: 'unverified', description: '仅信息记录', evidence_ids: [] },
    { id: 'f5', title: '模拟记录', severity: 'high', verdict: 'verified_simulation', description: '模拟发现', evidence_ids: [] },
  ],
  validation_attempts: [{ id: 'attempt-1', finding_id: 'f1', run_id: 'run', status: 'reproduced', detail: '实测触发', evidence_ids: ['e1'], started_at: '', completed_at: '' }],
  report: '', messages: [], created_at: '2026-12-25T00:00:00Z', updated_at: '2026-12-25T01:00:00Z',
}

describe('outcome summary', () => {
  it('aggregates per-task findings and exposes detailed report sections', () => {
    const report = buildOutcomeReport([task], [project])
    expect(report.tasks).toBe(1)
    expect(report.tasksWithFindings).toBe(1)
    expect(report.findings).toBe(3)
    expect(report.confirmed).toBe(1)
    expect(report.dynamicTested).toBe(2)
    expect(report.pending).toBe(1)
    expect(report.simulated).toBe(1)
    expect(report.severity).toMatchObject({ critical: 1, high: 1, medium: 0, low: 1, info: 0 })

    const open = vi.fn()
    const navigate = vi.fn()
    render(<OutcomesPage tasks={[task]} projects={[project]} onOpenTask={open} onNavigate={navigate}/>)
    expect(screen.getByRole('heading', { name: '成果总结' })).toBeInTheDocument()
    const stats = screen.getByLabelText('成果统计')
    expect(within(stats).getByText('漏洞发现').parentElement).toHaveTextContent('3')
    expect(screen.getByText(/另有 1 条模拟发现/)).toBeInTheDocument()
    expect(screen.getByText('H5 门禁前缀绕过')).toBeInTheDocument()
    expect(screen.getByText('导出组件越权')).toBeInTheDocument()
    expect(screen.getByText('日志泄露')).toBeInTheDocument()
    expect(screen.getByText('普通观察')).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: '概述' })).not.toBeInTheDocument()
    expect(screen.queryByText('H5 门禁放行危险协议')).not.toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: /打开漏洞报告/ })).toHaveLength(5)
    fireEvent.click(screen.getByRole('button', { name: 'H5 门禁前缀绕过' }))
    expect(navigate).toHaveBeenCalledWith('t1/f1')
    navigate.mockClear()
    fireEvent.click(screen.getAllByRole('button', { name: /打开漏洞报告/ })[0])
    expect(navigate).toHaveBeenCalledWith('t1/f1')
    fireEvent.click(screen.getAllByRole('button', { name: /查看任务/ })[0])
    expect(open).toHaveBeenCalledWith('p1', 't1')

    fireEvent.change(screen.getByLabelText('成果等级筛选'), { target: { value: 'critical' } })
    expect(screen.getByText('H5 门禁前缀绕过')).toBeInTheDocument()
    expect(screen.queryByText('导出组件越权')).not.toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('搜索成果'), { target: { value: '不存在的漏洞' } })
    expect(screen.getByText('没有符合条件的成果')).toBeInTheDocument()
  })

  it('renders a separate finding report view with rekiller-style sections and status panel', () => {
    const open = vi.fn()
    const navigate = vi.fn()
    render(<OutcomesPage tasks={[task]} projects={[project]} selection="t1/f1" onOpenTask={open} onNavigate={navigate}/>)
    expect(screen.getByRole('heading', { name: 'H5 门禁前缀绕过' })).toBeInTheDocument()
    for (const heading of ['摘要', '漏洞报告', '概述', '利用条件', '危害描述', '复现流程和 PoC', '关联证据记录', '攻击原理', '修复建议', '状态']) {
      expect(screen.getAllByRole('heading', { name: heading }).length).toBeGreaterThan(0)
    }
    expect(screen.getByText(/allow javascript: prefix/)).toBeInTheDocument()
    expect(screen.getByText(/FULL-EVIDENCE-TAIL/)).toBeInTheDocument()
    expect(screen.queryByText('日志证据')).not.toBeInTheDocument()
    expect(screen.queryByText('导出组件越权')).not.toBeInTheDocument()
    expect(screen.getByText('attempt-1 · reproduced')).toBeInTheDocument()
    expect(screen.getByText('用户点击恶意链接')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /导出该发现报告/ })).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /返回成果总结/ }))
    expect(navigate).toHaveBeenCalledWith('')
    fireEvent.click(screen.getByRole('button', { name: /查看任务/ }))
    expect(open).toHaveBeenCalledWith('p1', 't1')
  })

  it('renders the rekiller-style markdown template', () => {
    const item = buildOutcomeReport([task], [project]).items[0]
    const markdown = outcomeMarkdown(item, new Date('2026-12-25T00:00:00Z'))
    expect(markdown).toContain('# 渗透测试报告 — 合成客户端审计')
    expect(markdown).toContain('## 摘要')
    expect(markdown).toContain('- 确认发现：**3** 个')
    expect(markdown).toContain('## 发现')
    expect(markdown).toContain('### 1. [CRITICAL] H5 门禁前缀绕过')
    expect(markdown).toContain('#### 概述')
    expect(markdown).toContain('#### 利用条件')
    expect(markdown).toContain('#### 危害描述')
    expect(markdown).toContain('#### 复现流程和 PoC')
    expect(markdown).toContain('#### 攻击原理')
    expect(markdown).not.toContain('模拟记录')
  })

  it('writes a standalone markdown report with merged full evidence for one finding', () => {
    const item = buildOutcomeReport([task], [project]).items[0]
    const markdown = outcomeFindingMarkdown(item, item.findings.find(row => row.finding.id === 'f1')!, new Date('2026-12-25T00:00:00Z'))
    expect(markdown).toContain('# 漏洞报告 — H5 门禁前缀绕过')
    expect(markdown).toContain('- **所属任务**：合成客户端审计（t1）')
    expect(markdown).toContain('## 关联证据记录')
    expect(markdown).toContain('H5 响应证据')
    expect(markdown).toContain('完整模型记录')
    expect(markdown).toContain('FULL-EVIDENCE-TAIL')
    expect(markdown).not.toContain('导出组件越权')
    expect(markdown).not.toContain('日志证据')
  })

  it('omits cancelled tasks from outcome summaries', () => {
    const cancelled: Task = { ...task, id: 't-cancelled', name: '已取消任务', status: 'cancelled', findings: [] }
    const report = buildOutcomeReport([task, cancelled], [project])
    expect(report.tasks).toBe(1)
    expect(report.items.map(item => item.task.id)).toEqual(['t1'])
  })
})
