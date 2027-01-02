import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { vi, describe, expect, it } from 'vitest'
import App, { Badge } from './App'
import { emptyState, type State, type Task } from './types'

const projectA = { device_serial:'emulator-5554', id: 'p-a', name: '项目 A', description: '合成测试', scope: ['https://a.example.test'], created_at: '2026-10-19T00:00:00Z' }
const projectB = { ...projectA, id: 'p-b', name: '项目 B', scope: ['https://b.example.test'] }
const task: Task = { id: 't-1', project_id: projectA.id, name: '合成权限验证', module: 'backend', entry: 'https://a.example.test', goal: '验证授权对象', status: 'completed', mode: 'simulation', graph_version: 2, nodes: [{ id: 'n1', title: '模拟动态验证', kind: 'dynamic', status: 'completed', depends_on: [], summary: '仅模拟', evidence_ids: [] }], events: [], evidence: [], findings: [{ id: 'f1', title: '合成发现', severity: 'medium', verdict: 'verified_simulation', description: '模拟差异', evidence_ids: [] }], report: '# 模拟报告', messages: [], created_at: '2026-10-19T00:00:00Z', updated_at: '2026-10-19T00:00:00Z' }
function mockAPI(initial: Partial<State> = {}, handler?: (path: string, init?: RequestInit) => unknown) {
  const state = { ...emptyState, ...initial }
  const emptyOverview = {tasks:{total:0}, findings:0, confirmed:0, dynamic_tested:0, pending:0, simulated:0, knowledge:0, severity:{}, recent_tasks:[], recent_findings:[], activity:[]}
  const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const path = String(input)
    const body = handler?.(path, init)
    return { ok: true, json: async () => body ?? (path==='/api/overview'?emptyOverview:path==='/api/devices'?{devices:[{serial:'emulator-5554',registered:true,state:'online',model:'Pixel Demo'}]}:state) } as Response
  })
  vi.stubGlobal('fetch', fetchMock)
  return { state, fetchMock }
}

describe('HydraRe workspace', () => {
  it('starts with a true empty workspace and no demo entry point', async () => {
    const { fetchMock } = mockAPI({})
    render(<App/>)
    await screen.findByRole('heading', { name: '工作总览' })
    expect(await screen.findByText('暂无任务记录')).toBeInTheDocument()
    expect(fetchMock.mock.calls.some(([url]) => url === '/api/demo')).toBe(false)
    expect(screen.queryByRole('button', { name: /启动模拟示例/ })).not.toBeInTheDocument()
  })

  it('creates projects with individual trimmed scope entries', async () => {
    const { fetchMock } = mockAPI({}, path => path === '/api/projects' ? projectA : undefined)
    render(<App/>)
    await screen.findByRole('heading', { name: '工作总览' })
    fireEvent.click(screen.getByRole('button', { name: /创建项目/ }))
    const dialog = screen.getByRole('dialog')
    fireEvent.change(within(dialog).getByLabelText('项目名称'), { target: { value: ' 项目 A ' } })
    fireEvent.change(within(dialog).getByLabelText(/授权范围/), { target: { value: ' https://a.example.test\nhttps://b.example.test ' } })
    expect(within(dialog).queryByLabelText('项目执行设备 / 模拟器')).not.toBeInTheDocument()
    fireEvent.click(within(dialog).getByRole('button', { name: '创建项目' }))
    await waitFor(() => expect(fetchMock).toHaveBeenCalledWith('/api/projects', expect.objectContaining({ body: JSON.stringify({ name: '项目 A', description: '', scope: ['https://a.example.test', 'https://b.example.test'] }) })))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })

  it('keeps input focus during background polling and closes the dialog with Escape', async () => {
    vi.useFakeTimers()
    mockAPI()
    await act(async () => { render(<App/>); await Promise.resolve() })
    fireEvent.click(screen.getByRole('button', { name: /创建项目/ }))
    const description = screen.getByLabelText('项目说明')
    description.focus()
    fireEvent.change(description, { target: { value: '保持焦点' } })
    await act(async () => { await vi.advanceTimersByTimeAsync(2000) })
    expect(description).toHaveFocus()
    expect(description).toHaveValue('保持焦点')
    fireEvent.keyDown(document, { key: 'Escape' })
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('keeps mobile navigation focus inside the drawer and restores page scrolling when closed', async () => {
    mockAPI()
    document.body.style.overflow = 'auto'
    const { unmount } = render(<App/>)
    await screen.findByRole('heading', { name: '工作总览' })
    const trigger = screen.getByRole('button', { name: '打开导航' })
    trigger.focus()
    fireEvent.click(trigger)
    expect(document.body.style.overflow).toBe('hidden')
    const nav = screen.getByRole('navigation', { name: '主导航' })
    expect(within(nav).getByRole('link', { name: /工作总览/ })).toHaveFocus()
    within(nav).getByRole('link', { name: /设置/ }).focus()
    fireEvent.keyDown(document, { key: 'Tab' })
    expect(screen.getByRole('button', { name: '收起目录' })).toHaveFocus()
    fireEvent.keyDown(document, { key: 'Escape' })
    expect(document.body.style.overflow).toBe('auto')
    expect(trigger).toHaveFocus()
    fireEvent.click(trigger)
    fireEvent(window, new Event('resize'))
    expect(document.body.style.overflow).toBe('auto')
    fireEvent.click(trigger)
    fireEvent.keyDown(document, { key: 'k', ctrlKey: true })
    expect(trigger).toHaveAttribute('aria-expanded', 'false')
    expect(screen.getByRole('dialog', { name: '快速导航' })).toBeInTheDocument()
    fireEvent.keyDown(document, { key: 'Escape' })
    expect(document.body.style.overflow).toBe('auto')
    fireEvent.click(trigger)
    unmount()
    expect(document.body.style.overflow).toBe('auto')
    document.body.style.overflow = ''
  })

  it('preselects the project used to create a task', async () => {
    window.location.hash = '#projects'
    mockAPI({ projects: [projectA, projectB] })
    render(<App/>)
    await screen.findByRole('heading', { name: '项目 B' })
    const projectCard = screen.getByRole('heading', { name: '项目 B' }).closest('article')!
    fireEvent.click(within(projectCard).getByRole('button', { name: '创建任务' }))
    expect(screen.getByLabelText('所属项目')).toHaveValue('p-b')
    expect(screen.getByText(/授权范围：https:\/\/b.example.test/)).toBeInTheDocument()
  })

  it('shows simulated verification explicitly and links the saved evidence view', async () => {
    window.location.hash = '#tasks/t-1'
    mockAPI({ projects: [projectA], tasks: [task] })
    render(<App/>)
    await screen.findByRole('heading', { name: task.name })
    expect(screen.getByText(/不证明真实目标存在漏洞/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('tab', { name: /发现/ }))
    expect(screen.getByText('模拟验证通过')).toBeInTheDocument()
    expect(screen.queryByText('动态验证通过')).not.toBeInTheDocument()
  })

  it('routes every finding to its own report page and keeps evidence out of the index', async () => {
    const reportTask: Task = {
      ...task,
      mode: 'native',
      entry: 'sample:s1',
      evidence: [
        { id: 'e1', title: '客户端模型执行记录（待人工复核）', kind: 'native', content: 'record one', created_at: projectA.created_at },
        { id: 'e2', title: '动态验证 · 外部深链 URL 调用门有效', kind: 'validation_attempt', content: 'record two', created_at: projectA.created_at },
      ],
      findings: [
        { id: 'f-report-1', title: '外部深链 URL 调用门有效', severity: 'info', verdict: 'unverified', module: 'reverse', description: '第一发现的完整描述不应在索引页展开', evidence_ids: ['e1', 'e2'] },
        { id: 'f-report-2', title: '第二个发现', severity: 'high', verdict: 'unverified', module: 'reverse', description: '第二个发现的完整描述也不应在索引页展开', evidence_ids: [] },
      ],
    }
    window.location.hash = '#tasks/t-1'
    mockAPI({ projects: [projectA], tasks: [reportTask] })
    render(<App/>)
    await screen.findByRole('heading', { name: reportTask.name })
    fireEvent.click(screen.getByRole('tab', { name: /发现/ }))
    expect(screen.getByRole('button', { name: '外部深链 URL 调用门有效' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '第二个发现' })).toBeInTheDocument()
    expect(screen.queryByText('第一发现的完整描述不应在索引页展开')).not.toBeInTheDocument()
    expect(screen.queryByText('客户端模型执行记录（待人工复核）')).not.toBeInTheDocument()
    const openButtons = screen.getAllByRole('button', { name: /打开漏洞报告/ })
    expect(openButtons).toHaveLength(2)
    fireEvent.click(openButtons[0])
    expect(window.location.hash).toBe('#outcomes/t-1/f-report-1')
  })

  it('shows a service error and provides a retry without inventing data', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new Error('连接被拒绝')))
    render(<App/>)
    await screen.findByRole('alert')
    expect(screen.getByText('服务连接异常')).toBeInTheDocument()
    expect(await screen.findByText('任务记录暂不可用')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '重试' })).toBeEnabled()
  })

  it('renders original intelligence while retaining encrypted-storage status', async () => {
    window.location.hash = '#intelligence'
    mockAPI({ projects: [projectA], intelligence: [{ id: 'i1', project_id: projectA.id, task_id: '', type: 'token', value: 'synthetic-original-token', masked: false, encrypted:true, source: '合成测试', scope_status: 'unassessed', created_at: projectA.created_at }] })
    render(<App/>)
    await screen.findByRole('heading', { name: '情报库' })
    expect(screen.getByText('synthetic-original-token')).toBeInTheDocument()
    expect(screen.getByText('加密存储 · 原文可见')).toBeInTheDocument()
    expect(within(screen.getByRole('article', { name: 'Token' })).getByText('待评估')).toBeInTheDocument()
  })

  it('shows a small popup when a CTF task newly produces a flag without popping existing results', async () => {
    vi.useFakeTimers()
    window.location.hash = '#overview'
    const base: Task = { ...task, id: 'ctf-1', name: 'CTF 测试题', module: 'ctf', platform: 'ctf', status: 'running', flag: '', findings: [] }
    let currentTasks = [base]
    mockAPI({ projects: [projectA], tasks: currentTasks }, path => path === '/api/state' ? { ...emptyState, projects: [projectA], tasks: currentTasks } : undefined)
    await act(async () => { render(<App/>); await Promise.resolve(); await Promise.resolve(); await Promise.resolve() })
    expect(screen.queryByText('CTF flag 产出')).not.toBeInTheDocument()
    currentTasks = [{ ...base, flag: 'flag{popup_result}' }]
    await act(async () => { await vi.advanceTimersByTimeAsync(1900) })
    expect(screen.getByText('CTF flag 产出')).toBeInTheDocument()
    expect(screen.getByText('flag{popup_result}')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '查看任务' })).toBeInTheDocument()
    vi.useRealTimers()
  })

  it('shows flag popups from the global CTF feed on global pages', async () => {
    vi.useFakeTimers()
    window.location.hash = '#overview'
    let items: { task_id: string; project_id: string; task_name: string; flag: string }[] = [{ task_id: 'ctf-global', project_id: projectA.id, task_name: '全局题目', flag: '' }]
    mockAPI({ projects: [projectA], tasks: [] }, path => {
      if (path === '/api/state') return { ...emptyState, projects: [projectA], tasks: [] }
      if (path === '/api/ctf/flags') return { items }
      return undefined
    })
    await act(async () => { render(<App/>); await Promise.resolve(); await Promise.resolve(); await Promise.resolve() })
    expect(screen.queryByText('CTF flag 产出')).not.toBeInTheDocument()
    items = [{ task_id: 'ctf-global', project_id: projectA.id, task_name: '全局题目', flag: 'NSSCTF{from_feed}' }]
    await act(async () => { await vi.advanceTimersByTimeAsync(1900) })
    expect(screen.getByText('CTF flag 产出')).toBeInTheDocument()
    expect(screen.getByText('NSSCTF{from_feed}')).toBeInTheDocument()
    expect(screen.getByText('全局题目')).toBeInTheDocument()
    vi.useRealTimers()
  })

  it('does not pop up flags that already existed when the application opened', async () => {
    window.location.hash = '#overview'
    const existing: Task = { ...task, id: 'ctf-old', name: '已有结果', module: 'ctf', platform: 'ctf', status: 'completed', flag: 'flag{existing_result}', findings: [] }
    mockAPI({ projects: [projectA], tasks: [existing] })
    render(<App/>)
    await screen.findByRole('heading', { name: '工作总览' })
    await waitFor(() => expect(screen.queryByText('CTF flag 产出')).not.toBeInTheDocument())
  })

  it('never converts an unverified verdict into a verified conclusion', () => {
    render(<Badge value="unverified"/>)
    expect(screen.getByText('未验证')).toBeInTheDocument()
    expect(screen.queryByText('模拟验证通过')).not.toBeInTheDocument()
  })

  it('persists an explicit theme choice in browser storage', async () => {
    mockAPI()
    render(<App/>)
    await screen.findByRole('heading', { name: '工作总览' })
    fireEvent.click(screen.getByRole('button', { name: '切换深色主题' }))
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(window.localStorage.getItem('hydrare-theme')).toBe('dark')
    fireEvent.click(screen.getByRole('button', { name: '切换浅色主题' }))
    expect(document.documentElement.dataset.theme).toBe('light')
  })

  it('accepts samples above the former size limit as multipart data', async () => {
    window.location.hash = '#samples'
    const { fetchMock } = mockAPI({projects:[projectA]})
    render(<App/>)
    await screen.findByRole('heading', { name: '样本库' })
    const input = screen.getByLabelText('选择样本文件')
    const oversized = new File(['synthetic'], 'large.apk')
    Object.defineProperty(oversized, 'size', { value: 32 * 1024 * 1024 + 1 })
    fireEvent.change(input, { target: { files: [oversized] } })
    await waitFor(() => expect(fetchMock).toHaveBeenCalledWith('/api/samples', expect.objectContaining({ method: 'POST', body: expect.any(FormData), headers: undefined })))
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })
})
