import { taskGoalNames, taskGoalParts, type TaskGoalParts } from './taskGoals'
import type { TaskModule, TaskPlatform } from './types'

export default function TaskGoalField({ module, value, onChange, hasDirection, platform }: {
  module: TaskModule
  value: TaskGoalParts
  onChange: (value: TaskGoalParts) => void
  hasDirection: boolean
  platform?: TaskPlatform | string
}) {
  const defaults = taskGoalParts(platform)[module]
  const isDefault = value.purpose === defaults.purpose && value.acceptance === defaults.acceptance
  return <div className="task-goal-field">
    <div className="task-goal-heading">
      <span id="task-goal-title" className="task-goal-label">终点 / 验收目标</span>
      <button type="button" className="button" disabled={!hasDirection || isDefault} onClick={() => onChange({ ...defaults })}>恢复默认目标</button>
    </div>
    <span className="field-hint" id="task-goal-hint">
      {hasDirection ? `${taskGoalNames[module]} · ${isDefault ? '默认目标' : '自定义目标'}。目的与共同验收是两个独立文本，创建任务时再拼接；切换方向会保留各方向在当前表单中的草稿。` : '请先选择测试方向，系统将填入对应目标。'}
    </span>
    <div className="task-goal-sections" role="group" aria-labelledby="task-goal-title">
      <div className="task-goal-section">
        <label htmlFor="task-goal-purpose">目的</label>
        <textarea id="task-goal-purpose" value={hasDirection ? value.purpose : ''} onChange={event => onChange({ ...value, purpose: event.target.value })} disabled={!hasDirection} required rows={7} maxLength={4000} placeholder="描述本次任务要验证的对象、方向和目标"/>
      </div>
      <div className="task-goal-section">
        <label htmlFor="task-goal-acceptance">共同验收</label>
        <textarea id="task-goal-acceptance" value={hasDirection ? value.acceptance : ''} onChange={event => onChange({ ...value, acceptance: event.target.value })} disabled={!hasDirection} rows={6} maxLength={4000} placeholder="描述动态验证、证据要求和交付标准"/>
      </div>
    </div>
    <p className="field-hint">宿主会持续核对验收目标；候选处理结束后，按证据缺口安排下一轮，需要登录等人工条件时明确等待。</p>
  </div>
}
