import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import ToolStatsPage from './ToolStatsPage'

const stats = {
  generated_at: '2027-01-02T12:00:00+08:00',
  skill_total_uses: 3, mcp_total_uses: 7, host_mcp_total_uses: 5, external_mcp_total_uses: 2,
  skill_used: 1, skill_configured: 2, mcp_used: 1, mcp_configured: 2,
  skills: [
    { id: 'jsb-chain-probe', name: 'JSB 链路探针剧本', uses: 3, success: 3, tasks: 1, last_used_at: '2027-01-02T11:30:00+08:00', configured: true, enabled: true },
    { id: 'ctf-web', name: 'CTF Web 方向解题', uses: 0, success: 0, tasks: 0, configured: true, enabled: true },
  ],
  mcp_servers: [
    {
      id: 'rea-mcp', name: 'REA MCP', configured: true, enabled: true, uses: 2, success: 1, tasks: 1,
      last_used_at: '2027-01-02T11:40:00+08:00',
      tools: [{ tool: 'get_page', name: 'get_page', uses: 2, success: 1, tasks: 1, last_used_at: '2027-01-02T11:40:00+08:00' }],
    },
    { id: 'pentest-mcp', name: 'Pentest MCP', configured: true, enabled: false, uses: 0, success: 0, tasks: 0, tools: [] },
    {
      id: 'hydrare_intel', name: 'HydraRe 宿主 MCP', host: true, configured: true, enabled: true, uses: 5, success: 5, tasks: 2,
      last_used_at: '2027-01-02T11:50:00+08:00',
      tools: [{ tool: 'intel_submit', name: 'intel_submit', uses: 5, success: 5, tasks: 2, last_used_at: '2027-01-02T11:50:00+08:00' }],
    },
  ],
  recent: [
    { id: 'u1', time: '2027-01-02T11:50:00+08:00', kind: 'mcp', name: 'intel_submit', server: 'hydrare_intel', tool: 'intel_submit', task_id: 'task-1', task_name: '样例任务', module: 'backend', status: 'success', source: 'host_mcp' },
    { id: 'u2', time: '2027-01-02T11:30:00+08:00', kind: 'skill', name: 'JSB 链路探针剧本', task_id: 'task-1', task_name: '样例任务', module: 'reverse', status: 'loaded', source: 'skill_load' },
  ],
}

function stub() {
  const fetchMock = vi.fn(async (path: string) => {
    if (path !== '/api/tool-stats') throw new Error('unexpected ' + path)
    return { ok: true, json: async () => stats } as Response
  })
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

afterEach(() => vi.unstubAllGlobals())
describe('ToolStatsPage', () => {
  it('shows skill and MCP usage totals and tool directory entries', async () => {
    const fetchMock = stub()
    render(<ToolStatsPage />)
    expect(await screen.findByText('工具统计')).toBeTruthy()
    await waitFor(() => expect(screen.getByText('Skills 使用次数')).toBeTruthy())
    expect(screen.getByText('已使用 1 个 · 工具目录配置 2 个')).toBeTruthy()
    expect(screen.getByText('宿主 5 次 · 外部 MCP 2 次')).toBeTruthy()
    expect(screen.getAllByText('JSB 链路探针剧本').length).toBeGreaterThan(0)
    expect(screen.getByText('CTF Web 方向解题')).toBeTruthy()
    expect(screen.getByText('jsb-chain-probe')).toBeTruthy()
    expect(fetchMock).toHaveBeenCalledWith('/api/tool-stats', { cache: 'no-store' })

    fireEvent.click(screen.getByRole('tab', { name: /MCP 工具/ }))
    expect(screen.getByText('REA MCP')).toBeTruthy()
    expect(screen.getByText('get_page')).toBeTruthy()
    expect(screen.getByText('Pentest MCP')).toBeTruthy()
    expect(screen.getByText('HydraRe 宿主 MCP')).toBeTruthy()
    expect(screen.getByText('intel_submit')).toBeTruthy()

    fireEvent.click(screen.getByRole('tab', { name: /最近调用/ }))
    expect(screen.getAllByText('样例任务').length).toBeGreaterThanOrEqual(2)
    expect(screen.getByText('Skill 载入')).toBeTruthy()
  })

  it('filters entries and keeps a manual refresh action', async () => {
    const fetchMock = stub()
    render(<ToolStatsPage />)
    await waitFor(() => expect(screen.getByText('CTF Web 方向解题')).toBeTruthy())
    fireEvent.change(screen.getByLabelText('筛选工具名称或任务'), { target: { value: 'jsb' } })
    expect(screen.getByText('JSB 链路探针剧本')).toBeTruthy()
    expect(screen.queryByText('CTF Web 方向解题')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: /刷新统计/ }))
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2))
  })
})
