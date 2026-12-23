import {describe,expect,it} from 'vitest'
import {APP_VULNERABILITY_CATEGORIES,normalizeAppVulnerability} from './appVulnerabilities'

describe('app vulnerability taxonomy', () => {
  it('contains the eleven app categories in the requested order', () => {
    expect(APP_VULNERABILITY_CATEGORIES.map(category => category.label)).toEqual([
      '信息泄漏', '代码执行', '中间人攻击', '远程拒绝服务', '组件安全', '其他',
      '算法安全', '逻辑漏洞', '签名安全', '配置安全', 'WebView安全',
    ])
  })

  it('accepts labels and legacy ids', () => {
    expect(normalizeAppVulnerability('WebView安全')?.id).toBe('webview_security')
    expect(normalizeAppVulnerability('信息泄露')?.id).toBe('information_disclosure')
    expect(normalizeAppVulnerability('authorization_bypass')?.id).toBe('logic_flaw')
    expect(normalizeAppVulnerability('denial_of_service')?.id).toBe('remote_dos')
    expect(normalizeAppVulnerability('unknown')).toBeUndefined()
  })
})
