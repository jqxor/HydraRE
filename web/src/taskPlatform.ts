import type { Sample, TaskPlatform } from './types'

export const taskPlatformOptions: { id: TaskPlatform; label: string; icon: string }[] = [
  { id: 'android', label: 'Android', icon: 'phone' },
  { id: 'windows', label: 'Windows', icon: 'grid' },
  { id: 'linux', label: 'Linux', icon: 'code' },
]

export function normalizeTaskPlatform(value?: string): TaskPlatform {
  return value === 'windows' || value === 'linux' ? value : 'android'
}

export function taskPlatformLabel(value?: string): string {
  const platform = normalizeTaskPlatform(value)
  return taskPlatformOptions.find(option => option.id === platform)?.label || 'Android'
}

export function taskPlatformSummary(value?: string): string {
  switch (normalizeTaskPlatform(value)) {
    case 'windows': return 'Windows 宿主环境（无需 Android 设备） · 静态分析使用 Docker'
    case 'linux': return 'Docker / WSL Linux 环境（无需 Android 设备） · 静态分析使用 Docker'
    default: return 'Android 设备 · 静态分析使用 Docker'
  }
}

export function sampleMatchesPlatform(sample: Sample, platform?: string): boolean {
  const target = normalizeTaskPlatform(platform)
  if (target === 'android') return sample.platform === 'android' && /\.apk$/i.test(sample.name)
  if (target === 'windows') return sample.platform === 'windows' || sample.platform === 'binary'
  return sample.platform === 'linux' || sample.platform === 'binary'
}
