import type { Sample, TaskPlatform } from './types'

export const taskPlatformOptions: { id: TaskPlatform; label: string; icon: string }[] = [
  { id: 'android', label: 'Android', icon: 'phone' },
  { id: 'windows', label: 'Windows', icon: 'grid' },
  { id: 'linux', label: 'Linux', icon: 'code' },
  { id: 'ctf', label: 'CTF', icon: 'bolt' },
]

export const ctfDirectionOptions: { id: string; label: string; desc: string; icon: string }[] = [
  { id: 'web', label: 'Web', desc: 'Web 安全、接口与源码审计', icon: 'globe' },
  { id: 'reverse', label: '逆向', desc: '二进制 / APK / 算法还原', icon: 'code' },
  { id: 'pwn', label: 'Pwn', desc: '栈 / 堆 / ROP / 格式化串', icon: 'bolt' },
  { id: 'misc', label: 'Misc', desc: '隐写 / 取证 / 编码 / 流量', icon: 'box' },
  { id: 'crypto', label: 'Crypto', desc: '古典 / 现代密码 / 数学攻击', icon: 'lock' },
]

export function normalizeTaskPlatform(value?: string): TaskPlatform {
  return value === 'windows' || value === 'linux' || value === 'ctf' ? value : 'android'
}

export function taskPlatformLabel(value?: string): string {
  const platform = normalizeTaskPlatform(value)
  return taskPlatformOptions.find(option => option.id === platform)?.label || 'Android'
}

export function taskPlatformSummary(value?: string): string {
  switch (normalizeTaskPlatform(value)) {
    case 'windows': return 'Windows 宿主环境 · 无需 Android 设备 · 静态分析使用 Docker 工具容器'
    case 'linux': return 'Docker / WSL Linux 环境 · 无需 Android 设备 · 静态分析使用 Docker 工具容器'
    case 'ctf': return 'CTF 靶机环境 · Docker 工具容器（Web / 逆向 / Pwn / Misc / Crypto）'
    default: return 'Android 设备 · 静态分析使用 Docker 工具容器'
  }
}

export function ctfDirectionLabel(value: string): string {
  return ctfDirectionOptions.find(option => option.id === value)?.label || value
}

export function ctfDirectionsLabel(values?: string[]): string {
  if (!values?.length) return '未指定'
  return values.map(ctfDirectionLabel).join(' / ')
}

export function sampleMatchesPlatform(sample: Sample, platform?: string): boolean {
  const target = normalizeTaskPlatform(platform)
  if (target === 'ctf') return true
  if (target === 'android') return sample.platform === 'android' && /\.apk$/i.test(sample.name)
  if (target === 'windows') return sample.platform === 'windows' || sample.platform === 'binary'
  return sample.platform === 'linux' || sample.platform === 'binary'
}
