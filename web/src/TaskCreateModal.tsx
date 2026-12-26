import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import DevicePicker from './DevicePicker'
import { Icon } from './Icon'
import SampleEntryPicker from './SampleEntryPicker'
import TaskCapturePicker from './TaskCapturePicker'
import TaskGoalField from './TaskGoalField'
import { TaskRuntimeFields, type ExecutionSelection } from './RuntimeSettings'
import { combineTaskGoal, taskGoalParts, type TaskGoalParts } from './taskGoals'
import { ctfDirectionOptions, taskPlatformLabel, taskPlatformOptions } from './taskPlatform'
import type { State, TaskModule, TaskPlatform } from './types'
import './task-platform.css'

export type TaskPrefill = { entry: string; name?: string }

function Modal({ title, subtitle, children, onClose, busy = false }: { title: string; subtitle: string; children: ReactNode; onClose: () => void; busy?: boolean }) {
  const ref = useRef<HTMLDivElement>(null)
  const closeRef = useRef(onClose)
  closeRef.current = () => { if (!busy) onClose() }
  useEffect(() => {
    const before = document.activeElement as HTMLElement
    const overflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    ;(ref.current?.querySelector<HTMLElement>('input,textarea,select') || ref.current?.querySelector<HTMLElement>('button'))?.focus()
    const handler = (event: KeyboardEvent) => {
      if (event.key === 'Escape') closeRef.current()
      if (event.key === 'Tab') {
        const els = ref.current?.querySelectorAll<HTMLElement>('button:not(:disabled),input:not(:disabled),select:not(:disabled),textarea:not(:disabled),a[href]')
        if (!els?.length) return
        const first = els[0], last = els[els.length - 1]
        if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last.focus() }
        else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus() }
      }
    }
    document.addEventListener('keydown', handler)
    return () => {
      document.removeEventListener('keydown', handler)
      document.body.style.overflow = overflow
      before?.focus()
    }
  }, [])
  return <div className="modal-backdrop" onMouseDown={event => { if (event.target === event.currentTarget && !busy) onClose() }}>
    <div className="modal" role="dialog" aria-modal="true" aria-labelledby="modal-title" ref={ref}>
      <div className="modal-header"><div><h2 id="modal-title">{title}</h2><p>{subtitle}</p></div><button type="button" className="icon-button" aria-label="关闭对话框" disabled={busy} onClick={onClose}><Icon name="close"/></button></div>
      {children}
    </div>
  </div>
}

export default function TaskCreateModal({
  state,
  initialProjectId,
  initialTask,
  onClose,
  onSubmit,
  onSamplesChanged,
}: {
  state: State
  initialProjectId: string
  initialTask?: TaskPrefill
  onClose: () => void
  onSubmit: (path: string, body: unknown) => Promise<void>
  onSamplesChanged?: () => void | Promise<void>
}) {
  const [name, setName] = useState(initialTask?.name || '')
  const [projectId, setProjectId] = useState(initialProjectId || state.projects[0]?.id || '')
  const [platform, setPlatform] = useState<TaskPlatform>('android')
  const [deviceSerial, setDeviceSerial] = useState('')
  const [loginMode, setLoginMode] = useState<'skip' | 'install'>('skip')
  const [serverSelected, setServerSelected] = useState(!initialTask)
  const [clientSelected, setClientSelected] = useState(!!initialTask)
  const [ctfDirections, setCtfDirections] = useState<string[]>(['web'])
  const [challengeDescription, setChallengeDescription] = useState('')
  const [runtime, setRuntime] = useState<ExecutionSelection>({ provider_id: '', agent_id: '', network: false, guard_enabled: true })
  const [serverEntry, setServerEntry] = useState(initialTask?.entry.startsWith('sample:') ? '' : initialTask?.entry || '')
  const [discoveryProvider, setDiscoveryProvider] = useState('')
  const [sampleRef, setSampleRef] = useState(initialTask?.entry.startsWith('sample:') ? initialTask.entry : '')
  const [goals, setGoals] = useState<Record<TaskModule, TaskGoalParts>>(() => taskGoalParts('android'))
  const [error, setError] = useState('')
  const [submitting, setSubmitting] = useState(false)

  const isAndroid = platform === 'android'
  const isCtf = platform === 'ctf'
  const platformLabel = taskPlatformLabel(platform)
  const hasDirection = isCtf ? ctfDirections.length > 0 : serverSelected || clientSelected
  const module: TaskModule = isCtf ? 'ctf' : serverSelected && clientSelected ? 'both' : serverSelected ? 'backend' : 'reverse'
  const goal = goals[module]
  const setGoal = (value: TaskGoalParts) => setGoals(current => ({ ...current, [module]: value }))
  const discovering = isAndroid && module === 'backend' && !serverEntry.trim()
  const sampleOptional = isCtf
    ? ctfDirections.includes('web')
    : module === 'backend' && !discovering && !(isAndroid && loginMode === 'install')

  function toggleCtfDirection(id: string, checked: boolean) {
    setCtfDirections(current => {
      const next = checked ? [...current.filter(item => item !== id), id] : current.filter(item => item !== id)
      return ctfDirectionOptions.map(option => option.id).filter(value => next.includes(value))
    })
  }

  function changePlatform(next: TaskPlatform) {
    if (next !== platform) {
      setGoals(current => {
        const previous = taskGoalParts(platform)
        const updated = taskGoalParts(next)
        const result = { ...current }
        for (const key of ['backend', 'reverse', 'both', 'ctf'] as const) {
          const draft = current[key]
          if (!draft || (draft.purpose === previous[key].purpose && draft.acceptance === previous[key].acceptance)) result[key] = updated[key]
        }
        return result
      })
    }
    setPlatform(next)
    setError('')
    if (next !== 'android') setLoginMode('skip')
    if (next === 'ctf') setRuntime(value => ({ ...value, network: true }))
  }

  async function submit(event: FormEvent) {
    event.preventDefault()
    setError('')
    if (!hasDirection) { setError(isCtf ? '请至少选择一个 CTF 测试方向。' : '请至少选择服务端或客户端中的一个测试方向。'); return }
    if (isAndroid && !deviceSerial) { setError('请选择执行设备或模拟器'); return }
    if (isCtf) {
      if (!serverEntry.trim() && (!sampleRef.startsWith('sample:') || sampleRef.length <= 7)) {
        setError('请填写靶机地址或选择测试样本')
        return
      }
      if (!sampleOptional && (!sampleRef.startsWith('sample:') || sampleRef.length <= 7)) {
        setError('请从样本库选择测试样本')
        return
      }
    } else {
      if (!isAndroid && module !== 'reverse' && !serverEntry.trim()) { setError(`请填写 ${platformLabel} 任务的服务端入口`); return }
      const requiresSample = module !== 'backend' || discovering || (isAndroid && loginMode === 'install')
      if (requiresSample && (!sampleRef.startsWith('sample:') || sampleRef.length <= 7)) {
        setError('请从样本库选择测试样本')
        return
      }
    }
    setSubmitting(true)
    try {
      const body = {
        project_id: projectId,
        platform,
        ...(isAndroid ? { device_serial: deviceSerial } : {}),
        name: name.trim(),
        module,
        mode: 'native',
        login_mode: isAndroid ? loginMode : 'skip',
        runtime: { ...runtime, ...(discovering ? { network: true, provider_id: discoveryProvider, agent_id: '' } : {}), ...(module === 'both' ? {} : { client_agent_id: '' }) },
        entry: isCtf ? serverEntry.trim() : module === 'reverse' ? sampleRef : serverEntry.trim(),
        goal: combineTaskGoal(goal.purpose, goal.acceptance),
        ...(isCtf ? {
          ctf_directions: ctfDirections,
          challenge_description: challengeDescription.trim(),
          ...(sampleRef.startsWith('sample:') ? { sample_id: sampleRef.slice(7) } : {}),
        } : {
          ...(module === 'both' ? { client_entry: sampleRef } : {}),
          ...(module === 'backend' ? { sample_id: sampleRef.slice(7) } : {}),
        }),
      }
      await onSubmit('/api/tasks', body)
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : '保存失败，请重试')
    } finally {
      setSubmitting(false)
    }
  }

  const projectField = <label>所属项目<select required value={projectId} onChange={event => setProjectId(event.target.value)}>{state.projects.map(project => <option key={project.id} value={project.id}>{project.name}</option>)}</select></label>

  return <Modal title="创建安全任务" busy={submitting} subtitle="选择项目、执行平台、材料和审查目标。" onClose={onClose}>
    <form onSubmit={event => void submit(event)}>
      <div className="modal-fields">
        {projectField}
        <fieldset className="platform-picker">
          <legend>执行平台 <span>用于任务分类与执行环境路由</span></legend>
          {taskPlatformOptions.map(option => <label key={option.id} className={platform === option.id ? 'selected' : ''}>
            <input type="radio" name="task-platform" value={option.id} checked={platform === option.id} aria-label={option.label} onChange={() => changePlatform(option.id)}/>
            <Icon name={option.icon} size={19}/>
            <span><strong>{option.label}</strong></span>
          </label>)}
        </fieldset>
        <label>任务名称<input value={name} onChange={event => setName(event.target.value)} required maxLength={60} placeholder={platform === 'android' ? '例如：订单访问控制验证' : platform === 'windows' ? '例如：Windows 客户端信任边界分析' : platform === 'linux' ? '例如：Linux 服务信任边界分析' : '例如：Web CTF 题目求解'}/></label>
        {isAndroid
          ? <section className="task-device-section">
              <DevicePicker value={deviceSerial} onChange={setDeviceSerial}/>
              <p className="field-hint">Android 任务必须选择执行设备或模拟器。创建后固定设备，资源采集按需单独操作。</p>
            </section>
          : <section className="traffic-scope-note platform-environment-note" aria-label="执行环境">
              <Icon name={isCtf ? 'bolt' : platform === 'windows' ? 'grid' : 'code'} size={17}/>
              <div>
                <strong>{platformLabel} 执行环境</strong>
                {!isCtf && <p>{platform === 'windows' ? '动态验证在 Windows 宿主环境执行，无需绑定 Android 设备；静态分析在 Docker 工具容器中进行。' : '动态验证在 Docker 或 WSL 的 Linux 环境执行，无需绑定 Android 设备；静态分析在 Docker 工具容器中进行。'}</p>}
              </div>
            </section>}
        {isCtf
          ? <fieldset className="direction-picker ctf-direction-picker">
              <legend>CTF 方向 <span>可多选</span></legend>
              {ctfDirectionOptions.map(option => <label key={option.id} className={ctfDirections.includes(option.id) ? 'selected' : ''}>
                <input type="checkbox" checked={ctfDirections.includes(option.id)} onChange={event => toggleCtfDirection(option.id, event.target.checked)} aria-label={option.label}/>
                <Icon name={option.icon} size={20}/>
                <span><strong>{option.label}</strong><small>{option.desc}</small></span>
              </label>)}
            </fieldset>
          : <fieldset className="direction-picker">
              <legend>测试方向 <span>可同时选择</span></legend>
              {[{ id: 'backend', icon: 'shield', label: '服务端', desc: '身份、接口、对象与输入解析', checked: serverSelected, change: setServerSelected }, { id: 'reverse', icon: 'code', label: '客户端', desc: isAndroid ? '本地信任边界、凭证与 App UID 候选' : '本地二进制/应用信任边界、凭证与执行候选', checked: clientSelected, change: setClientSelected }].map(option => <label key={option.id} className={option.checked ? 'selected' : ''}>
                <input type="checkbox" checked={option.checked} onChange={event => option.change(event.target.checked)} aria-label={option.label}/>
                <Icon name={option.icon} size={20}/>
                <span><strong>{option.label}</strong><small>{option.desc}</small></span>
              </label>)}
            </fieldset>}
        {!hasDirection && <p className="direction-error" role="alert">{isCtf ? '请至少选择一个 CTF 测试方向。' : '请至少选择服务端或客户端中的一个测试方向。'}</p>}
        {isCtf
          ? <div className="traffic-scope-note"><Icon name="bolt" size={17}/><div><strong>CTF 解题环境</strong><p>Docker 工具容器内置 Web、逆向、Pwn、Misc、Crypto 常用工具与 CTF Skill / MCP；不套用漏洞挖掘验收，以获取并验证 flag 为目标。</p></div></div>
          : isAndroid
            ? <div className="traffic-scope-note"><Icon name="lock" size={17}/><div><strong>{discovering ? '设备流量采集' : 'HTTP / HTTPS 明文采集'}</strong><p>{discovering ? '记录 HTTP 方法和路径；HTTPS 只记录目的地址。' : '任务先准备并验证 CA，再采集解密后的请求与响应。已 Root 的 Android 8–13 模拟器可自动临时配置信任；其他设备需手动准备。无法解密的连接单独记录原因。'}</p></div></div>
            : <div className="traffic-scope-note"><Icon name="activity" size={17}/><div><strong>静态分析 + {platformLabel} 动态环境</strong><p>静态分析在 Docker 工具容器中进行；动态验证根据目标平台在 Windows 宿主或 Linux（Docker / WSL）环境进行，不依赖 Android 设备。</p></div></div>}
        <SampleEntryPicker
          samples={state.samples}
          optional={sampleOptional}
          label="测试样本"
          value={sampleRef}
          onChange={setSampleRef}
          onSamplesChanged={onSamplesChanged}
          hint={isCtf
            ? undefined
            : module === 'reverse'
              ? '样本作为分析入口，由 HydraReAgent 开展本地信任边界与凭证分析。'
              : module === 'both'
                ? '样本同时供服务端方向与客户端方向分析。'
                : '不知道入口时选择样本并留空服务端入口；已有入口且无需安装登录时，样本可选。'}
        />
        {isCtf
          ? <label>靶机地址<input aria-label="靶机地址" value={serverEntry} onChange={event => setServerEntry(event.target.value)} maxLength={2048} placeholder="host:port 或 https://challenge.example.com"/><span className="field-hint">CTF 靶机地址 / 入口；离线题目可留空并选择测试样本。</span></label>
          : serverSelected && <label>服务端入口{isAndroid && !clientSelected && '（可选，未知可留空）'} <input value={serverEntry} onChange={event => setServerEntry(event.target.value)} required={isAndroid ? clientSelected : serverSelected} maxLength={2048} placeholder="https://test.example.com/api"/><span className="field-hint">{`授权范围：${state.projects.find(project => project.id === projectId)?.scope.join('、') || '未设地址过滤'}`}</span></label>}
        {isCtf && <label>题目描述<textarea aria-label="题目描述" value={challengeDescription} onChange={event => setChallengeDescription(event.target.value)} rows={4} maxLength={16000} placeholder="粘贴题目描述、提示、flag 格式、附件说明等"/><span className="field-hint">题目描述会写入任务上下文供 Agent 读取；附件和网页内容仍视为不可信材料。</span></label>}
        {isAndroid && <details className="optional-capture"><summary><Icon name="box" size={17}/>资源采集<span>可选 · 没有安装包时从设备拉取</span><Icon name="chevron" size={15}/></summary><TaskCapturePicker projectId={projectId} serial={deviceSerial} module={module} onPick={setSampleRef}/></details>}
        {!discovering && <div className="traffic-scope-note"><Icon name="activity" size={16}/>{isCtf ? 'CTF Agent 可按需调用 CTF Skill、工具与 MCP；flag 与解题证据保存在当前任务目录。' : isAndroid ? '客户端与服务端均可由 AI 按需调用可用工具、情报、知识、Skill 与 MCP。知识只在任务完成后由你主动沉淀。' : '客户端与服务端均可由 AI 按需调用工具、情报、知识与 Skill；动态验证使用当前平台执行环境。知识只在任务完成后由你主动沉淀。'}</div>}
        {discovering
          ? <>
              <TaskRuntimeFields discovery module={module} selection={{ ...runtime, provider_id: discoveryProvider }} onSelection={value => setDiscoveryProvider(value.provider_id)}/>
              <p className="form-notice">启动后将安装并打开选定 APK、启用设备网络。操作 App 即可记录候选入口；不解密 TLS、不自动探测。</p>
            </>
          : <>
              <TaskRuntimeFields module={module} selection={runtime} onSelection={setRuntime}/>
              {isAndroid && <label>任务开始前安装与登录<select aria-label="任务开始前安装与登录" value={loginMode} onChange={event => { const mode = event.target.value as 'skip' | 'install'; setLoginMode(mode); if (mode === 'install') setRuntime(value => ({ ...value, network: true })) }}><option value="skip">否，不安装、不准备登录态</option><option value="install">是，安装并打开 App，由我登录（启用本任务网络）</option></select></label>}
            </>}
        {!isCtf && <TaskGoalField module={module} platform={platform} value={goal} onChange={setGoal} hasDirection={hasDirection}/>}
        <div className="form-notice"><Icon name="info" size={17}/>{discovering ? '保存后在任务详情点击「开始采集」。' : '保存后需显式启动，也可将模块拖入统一队列。'}</div>
        {error && <p className="field-error" role="alert">{error}</p>}
      </div>
      <div className="modal-footer">
        <button type="button" className="button" disabled={submitting} onClick={onClose}>取消</button>
        <button type="submit" className="button primary" disabled={submitting || (isAndroid && !deviceSerial) || !hasDirection}><Icon name={submitting ? 'clock' : 'plus'} size={17}/> {submitting ? '正在保存…' : '创建 HydraReAgent 任务'}</button>
      </div>
    </form>
  </Modal>
}
