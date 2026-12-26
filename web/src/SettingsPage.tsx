import { Icon } from './Icon'
import { IntegrationPanel } from './IntegrationUI'
import UpdateSettings, { type UpdateStatus } from './UpdateSettings'
import WorkDirectorySettings from './WorkDirectorySettings'
import DownloadSourceSettings from './DownloadSourceSettings'
import RuntimeSettings, { type RuntimeSettingsView } from './RuntimeSettings'
import './settings.css'

export type SettingsSectionId = 'appearance' | 'work-directory' | 'download-source' | 'runtime' | 'runtime-limits' | 'runtime-defaults' | 'updates'

type SettingsDestination = {
  id: SettingsSectionId
  label: string
  title: string
  icon: string
  keywords: string
}

const groups: { label: string; items: SettingsDestination[] }[] = [
  {
    label: '偏好与存储',
    items: [
      { id: 'appearance', label: '界面偏好', title: '界面偏好', icon: 'sun', keywords: '主题 深色 浅色 外观' },
      { id: 'work-directory', label: '工作目录', title: '工作目录', icon: 'folder', keywords: '路径 存储 项目 样本' },
      { id: 'download-source', label: '下载源', title: '下载源', icon: 'download', keywords: '镜像 官方 下载 安装' },
    ],
  },
  {
    label: '运行环境',
    items: [
      { id: 'runtime', label: 'HydraReAgent', title: 'HydraReAgent 执行器', icon: 'code', keywords: '模型 Provider MCP Skill Agent 执行器' },
      { id: 'runtime-limits', label: '资源调度', title: '并发与资源调度', icon: 'bolt', keywords: '并发 内存 预算 token 调度' },
      { id: 'runtime-defaults', label: '默认项', title: '内置默认项', icon: 'box', keywords: '默认 工具 Docker 工具链' },
    ],
  },
  {
    label: '系统',
    items: [
      { id: 'updates', label: '在线更新', title: '版本与在线更新', icon: 'refresh', keywords: '版本 更新 升级 发布' },
    ],
  },
]

const sections = groups.flatMap(group => group.items)

export function settingsSectionFromRoute(value: string): SettingsSectionId {
  return sections.some(item => item.id === value) ? value as SettingsSectionId : 'appearance'
}

export default function SettingsPage({
  section,
  dark,
  onToggleTheme,
  onUpdateStatus,
}: {
  section?: string
  dark: boolean
  onToggleTheme: () => void
  onUpdateStatus?: (status: UpdateStatus) => void
}) {
  const active = settingsSectionFromRoute(section || '')
  const runtimeView: RuntimeSettingsView | null = active === 'runtime'
    ? 'runtime'
    : active === 'runtime-limits'
      ? 'limits'
      : active === 'runtime-defaults'
        ? 'defaults'
        : null

  return <div className="settings-page">
    <nav className="settings-tabs" aria-label="设置子功能">
      {groups.map((group, index) => <div className="settings-tab-group" key={group.label} role="group" aria-label={group.label}>
        {index > 0 && <span className="settings-tab-divider" aria-hidden="true"/>}
        {group.items.map(item => <a
          key={item.id}
          href={`#settings/${item.id}`}
          className="settings-tab"
          aria-current={active === item.id ? 'page' : undefined}
          title={`${item.title} · ${item.keywords}`}
        >
          <Icon name={item.icon} size={15}/>
          <span>{item.label}</span>
        </a>)}
      </div>)}
    </nav>
    <div className="settings-view">
      {active === 'appearance' && <IntegrationPanel title="界面偏好">
        <div className="setting-row">
          <div><strong>深色主题</strong><p>切换工作台外观，偏好保存在此浏览器中。</p></div>
          <button type="button" role="switch" aria-checked={dark} aria-label="深色主题" className={`theme-switch ${dark ? 'on' : ''}`} onClick={onToggleTheme}><span/></button>
        </div>
      </IntegrationPanel>}
      {active === 'work-directory' && <WorkDirectorySettings/>}
      {active === 'download-source' && <DownloadSourceSettings/>}
      {active === 'updates' && <UpdateSettings onStatusChange={onUpdateStatus}/>}
      {runtimeView && <RuntimeSettings
        view={runtimeView}
        onNavigateToRuntime={() => { window.location.hash = 'settings/runtime' }}
      />}
    </div>
  </div>
}
