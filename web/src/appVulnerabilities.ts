export type AppVulnerabilityCategory = {
  id: string
  label: string
  hint: string
}

export const APP_VULNERABILITY_CATEGORIES: AppVulnerabilityCategory[] = [
  {id: 'information_disclosure', label: '信息泄漏', hint: '凭证、隐私数据、内部配置或业务数据的未授权暴露。'},
  {id: 'code_execution', label: '代码执行', hint: '命令、脚本、动态加载或反序列化到达可控执行。'},
  {id: 'mitm', label: '中间人攻击', hint: '明文传输、信任任意证书或缺失完整性校验导致可拦截篡改。'},
  {id: 'remote_dos', label: '远程拒绝服务', hint: '远程输入导致崩溃、资源耗尽或持续不可用。'},
  {id: 'component_security', label: '组件安全', hint: '导出组件、Intent、Provider、Receiver 或 Service 边界问题。'},
  {id: 'other', label: '其他', hint: '无法归入现有类别的有效问题，仍需证据闭环。'},
  {id: 'algorithm_security', label: '算法安全', hint: '弱算法、错误模式、密钥管理或可预测随机数。'},
  {id: 'logic_flaw', label: '逻辑漏洞', hint: '业务状态、权限、金额、次数或流程绕过。'},
  {id: 'signature_security', label: '签名安全', hint: 'APK 签名校验缺失、调试签名、签名绕过或完整性校验缺陷。'},
  {id: 'configuration_security', label: '配置安全', hint: 'Manifest、网络安全配置、调试开关、备份或权限配置风险。'},
  {id: 'webview_security', label: 'WebView安全', hint: 'JSBridge、origin 校验、文件访问、CSP 或 WebView 加载边界问题。'},
]

const aliases: Record<string, string> = {
  information_disclosure: 'information_disclosure',
  privacy_disclosure: 'information_disclosure',
  sensitive_data: 'information_disclosure',
  code_execution: 'code_execution',
  rce: 'code_execution',
  mitm: 'mitm',
  man_in_the_middle: 'mitm',
  remote_dos: 'remote_dos',
  denial_of_service: 'remote_dos',
  component_security: 'component_security',
  exported_component: 'component_security',
  other: 'other',
  algorithm_security: 'algorithm_security',
  crypto_security: 'algorithm_security',
  logic_flaw: 'logic_flaw',
  business_logic: 'logic_flaw',
  authorization_bypass: 'logic_flaw',
  signature_security: 'signature_security',
  signature: 'signature_security',
  configuration_security: 'configuration_security',
  configuration: 'configuration_security',
  webview_security: 'webview_security',
  webview: 'webview_security',
  '信息泄漏': 'information_disclosure',
  '信息泄露': 'information_disclosure',
  '代码执行': 'code_execution',
  '中间人攻击': 'mitm',
  '远程拒绝服务': 'remote_dos',
  '组件安全': 'component_security',
  '其他': 'other',
  '算法安全': 'algorithm_security',
  '逻辑漏洞': 'logic_flaw',
  '签名安全': 'signature_security',
  '配置安全': 'configuration_security',
  'WebView安全': 'webview_security',
  'WebView 安全': 'webview_security',
}

export function normalizeAppVulnerability(value?: string): AppVulnerabilityCategory | undefined {
  const raw = value?.trim()
  if (!raw) return undefined
  const id = aliases[raw] || aliases[raw.toLowerCase()] || raw
  return APP_VULNERABILITY_CATEGORIES.find(category => category.id === id)
}

export function appVulnerabilityLabel(value?: string): string {
  return normalizeAppVulnerability(value)?.label || value || '未分类'
}
