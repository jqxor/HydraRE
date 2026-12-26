import type { TaskModule, TaskPlatform } from './types'

const acceptance = `【共同验收与交付】
AI 根据起点、目标与证据自主选路，不以漏洞数量作为验收条件。只交付有完整动态证据、可重复复现且有实际影响的漏洞；未验证、unknown、条件缺失或未复现的内容分别标明，不能写成已确认成果。未发现可验收漏洞时，如实交付覆盖范围、验证结果、断点与剩余风险。
只使用自有测试账号与可控测试数据；只读优先、最小请求与最小证明，不改密、不登出、不向他人发消息、不修改真实业务资料、不批量取数、不横向、不植入 webshell、不持久化。遇到真实用户数据立即停止，不落盘、不扩大请求，仅保留最小必要的非敏感证据；第三方服务须有独立授权。
交付可复现步骤、前置条件、版本/会话/状态、最小 PoC、证据引用与修复建议；弱信号、合法能力、低危配置及断链候选记录到当前项目/任务情报，写清发现位置、作用、利用价值、已知条件和升格条件，不直接作为业务漏洞交付。`

const backend = `【服务端目标】
从目标服务端入口建立“资产 → 身份 → 接口 → 对象 → 数据”的地图，识别域名/IP、暴露接口、组件、Web 服务、数据库及版本、认证方式与凭证来源，并将有依据的信息记录为情报。
围绕认证与会话、未授权访问、对象/功能/字段级越权、输入解析、文件处理与基础设施暴露面开展验证；覆盖适用的 SQL/NoSQL 注入、命令/模板注入、SSRF、路径穿越、反序列化、XXE、GraphQL 与业务逻辑候选，优先证明敏感数据访问或服务端代码执行的实际影响。
越权用自有测试账号（单账号即可，双账号差分可选）及已知测试对象做请求/响应差分；输入缺陷以最小可控差异、唯一回调标记或无害执行结果闭环。服务端 RCE 须证明可控逻辑实际执行及身份/权限上下文；报错、版本命中、回调可达或文件落地本身不能替代最终影响证明。
每条成果注明受影响入口、身份、对象、环境与版本、请求/响应、时间线或回调日志、影响范围及复现结果；没有源码时明确说明证据来自接口或动态行为。`

const clientAndroid = `【客户端目标】
分析客户端本地信任边界、凭证与可控执行链。默认在本任务授权的设备、模拟器或测试机上验收，使用所选样本和真实注册的自有测试账号（单账号即可）。Root、ADB、Frida 可用于环境准备、被动观察、正常交互或启动公开入口；必须由实际可控输入经 App 自身路径产生可重复的影响，不得把直接读取私有文件、注入执行、强制放行或伪造返回等工具赋予的效果当作漏洞。默认触发方式为点链接/收消息，ADB仅可等价启动公开入口；其他额外投递条件单列，不冒充一键链。默认不额外要求非 Root 真机、关闭 USB 调试或生产环境复验；只有用户在本任务目标中明确要求时，才将其作为必需验收项。生产可迁移性未验证时单独注明，不因此否定当前环境已闭环的链路。
只接收以下四类、且必须动态闭环：
A. App UID RCE：命令执行、任意代码加载或 so 覆盖后，可控逻辑确实执行，并以无害执行结果证明 App UID 与执行上下文；仅落地或加载不算。
B. 账号接管：凭证确实到达受控测试端，再从独立测试机器调用只读身份接口，以自有测试账号身份信息确认凭证归属（单账号即可，双账号差分可选）；仅本地读到、无出网或接口不接受凭证不算。
C. 隐私窃取：App 已有对应权限，触发不弹权限框、无可见预览/通知，受控接收端实测收到含唯一测试标记的截图、画面或私密测试数据；仅本机或 127.0.0.1 回取单列“本地回取”，不算外带。
D. 私有目录任意读写：须进一步证明自有测试账号真实凭证被读出并外带，或写原语与消费链相交并升级为实际代码执行；纯“可写”不报。
【App 漏洞分类】确认发现问题时，按以下类别归类：信息泄漏、代码执行、中间人攻击、远程拒绝服务、组件安全、其他、算法安全、逻辑漏洞、签名安全、配置安全、WebView安全；无法归入前项的放“其他”，不要只写泛化标题。
沿凭证、动态加载/命令执行、隐私、写入升格等候选链按证据推进。动态加载须逐项证明写原语、路径映射、真实消费点、可控代码执行及完整性校验条件；遇到断点记录原因和升格条件。导出组件、cleartext、TLS 配置、不可控崩溃和理论可达不单独作为成果。
每条结论提供 file:line、类/方法、包名/App 版本、设备/系统版本、测试账号与链路图；提供不依赖 adb 日志的录屏、受控接收端日志或唯一标记等证据。交付触发矩阵（实测 / 假设 / 排除，附原因与证据），以及“汇点全量表 → 写原语全量表 → 断点与升格条件”的排除清单。`

const clientWindows = `【Windows 客户端目标】
分析 Windows 客户端程序及其本地信任边界、凭证与可控执行链。默认在本任务授权的 Windows 宿主或测试机环境验收，使用所选样本和真实注册的自有测试账号（单账号即可）。调试器、脚本、内存观察与行为监控工具可用于环境准备、被动观察、正常交互或启动公开入口；必须由实际可控输入经目标程序自身路径产生可重复的影响，不得把直接修改内存、强制绕过校验、注入执行或伪造返回等工具赋予的效果当作漏洞。默认触发方式为打开文件、打开链接或接收消息/数据，命令行仅可等价启动公开入口；其他额外投递条件单列，不冒充一键链。默认不额外要求关闭安全防护、关闭系统保护或生产环境复验；只有用户在本任务目标中明确要求时，才将其作为必需验收项。生产可迁移性未验证时单独注明，不因此否定当前环境已闭环的链路。
只接收以下四类、且必须动态闭环：
A. Windows 客户端代码执行：命令执行、DLL/可执行文件/脚本加载或模块覆盖后，可控逻辑确实执行，并以无害执行结果证明执行身份与进程上下文；仅落地或加载不算。
B. 账号接管：凭证确实到达受控测试端，再从独立测试机器调用只读身份接口，以自有测试账号身份信息确认凭证归属（单账号即可，双账号差分可选）；仅本地读到、无出网或接口不接受凭证不算。
C. 敏感数据窃取：目标已有对应权限或数据访问能力，触发后不依赖用户额外授权完成敏感信息读取、截屏或采集，受控接收端实测收到含唯一测试标记的敏感数据；仅本机或 127.0.0.1 回取单列“本地回取”，不算外带。
D. 本地受保护路径/配置任意读写：须进一步证明自有测试账号真实凭证被读出并外带，或写原语与消费链相交并升级为实际代码执行；纯“可写”不报。
【Windows 客户端漏洞分类】确认发现问题时，按以下类别归类：信息泄漏、代码执行、中间人攻击、远程拒绝服务、组件安全、其他、算法安全、逻辑漏洞、签名安全、配置安全、DLL 劫持与加载；无法归入前项的放“其他”，不要只写泛化标题。
沿凭证、动态加载/命令执行、敏感数据、写入升格等候选链按证据推进。动态加载须逐项证明写原语、路径映射、真实消费点、可控代码执行及完整性校验条件；遇到断点记录原因和升格条件。明文传输、TLS 配置、不可控崩溃和理论可达不单独作为成果。
每条结论提供 file:line 或 RVA/函数偏移、模块名/版本、样本哈希、系统版本、测试账号与链路图；提供不依赖调试日志的录屏、受控接收端日志或唯一标记等证据。交付触发矩阵（实测 / 假设 / 排除，附原因与证据），以及“汇点全量表 → 写原语全量表 → 断点与升格条件”的排除清单。`

const clientLinux = `【Linux 客户端目标】
分析 Linux 客户端程序或服务及其本地信任边界、凭证与可控执行链。默认在本任务授权的 Linux 环境（Docker/WSL 或测试机）验收，使用所选样本和真实注册的自有测试账号（单账号即可）。调试器、脚本、内存观察与行为监控工具可用于环境准备、被动观察、正常交互或启动公开入口；必须由实际可控输入经目标程序自身路径产生可重复的影响，不得把直接修改内存、强制绕过校验、注入执行或伪造返回等工具赋予的效果当作漏洞。默认触发方式为文件、链接、数据输入或公开服务入口，其他额外投递条件单列，不冒充一键链。默认不额外要求关闭安全机制、禁用保护或生产环境复验；只有用户在本任务目标中明确要求时，才将其作为必需验收项。生产可迁移性未验证时单独注明，不因此否定当前环境已闭环的链路。
只接收以下四类、且必须动态闭环：
A. Linux 客户端代码执行：命令执行、动态库/可执行文件/脚本加载或模块覆盖后，可控逻辑确实执行，并以无害执行结果证明执行身份与进程上下文；仅落地或加载不算。
B. 账号接管：凭证确实到达受控测试端，再从独立测试机器调用只读身份接口，以自有测试账号身份信息确认凭证归属（单账号即可，双账号差分可选）；仅本地读到、无出网或接口不接受凭证不算。
C. 敏感数据窃取：目标已有对应权限或数据访问能力，触发后不依赖用户额外授权完成敏感信息读取或采集，受控接收端实测收到含唯一测试标记的敏感数据；仅本机或 127.0.0.1 回取单列“本地回取”，不算外带。
D. 本地受保护路径/配置任意读写：须进一步证明自有测试账号真实凭证被读出并外带，或写原语与消费链相交并升级为实际代码执行；纯“可写”不报。
【Linux 客户端漏洞分类】确认发现问题时，按以下类别归类：信息泄漏、代码执行、中间人攻击、远程拒绝服务、组件安全、其他、算法安全、逻辑漏洞、签名安全、配置安全、动态库劫持与加载；无法归入前项的放“其他”，不要只写泛化标题。
沿凭证、动态加载/命令执行、敏感数据、写入升格等候选链按证据推进。动态加载须逐项证明写原语、路径映射、真实消费点、可控代码执行及完整性校验条件；遇到断点记录原因和升格条件。明文传输、TLS 配置、不可控崩溃和理论可达不单独作为成果。
每条结论提供 file:line 或函数/符号、包名或可执行文件、样本哈希、系统/内核版本、测试账号与链路图；提供不依赖调试日志的录屏、受控接收端日志或唯一标记等证据。交付触发矩阵（实测 / 假设 / 排除，附原因与证据），以及“汇点全量表 → 写原语全量表 → 断点与升格条件”的排除清单。`

export const taskGoalNames: Record<TaskModule, string> = {
  backend: '服务端',
  reverse: '客户端',
  both: '双方向',
  ctf: 'CTF',
}

export type TaskGoalParts = { purpose: string; acceptance: string }

type DirectionModule = Exclude<TaskModule, 'ctf'>

const ctfPurpose = `【CTF 目标】
获取 flag 并提交可复现的解题过程与证据。`

const ctfAcceptance = `【共同验收与交付】
以获取并验证 flag 为唯一目标；成功时提交 flag、关键解题步骤、可复现脚本或命令、必要证据与失败尝试摘要。未获取 flag 时如实说明已完成探测、阻塞原因与下一步，不得猜测或编造 flag。
仅在题目授权范围内行动；不套用漏洞挖掘 E1–E4 或漏洞报告门槛。`

const backendPurpose = `${backend}
此方向不开展客户端利用链验证。`

function buildTaskGoalParts(client: typeof clientAndroid | typeof clientWindows | typeof clientLinux): Record<DirectionModule, TaskGoalParts> {
  return {
    backend: { purpose: backendPurpose, acceptance },
    reverse: {
      purpose: `${client}
仅开展客户端漏洞挖掘；服务端接口只用于客户端取得凭证后的只读身份归属验证，不开展服务端漏洞挖掘。`,
      acceptance,
    },
    both: {
      purpose: `${backend}

${client}

【双方向联合验收】
服务端与客户端分别记录覆盖、动态证据和结论，再汇总关联链。客户端凭证可用于只读身份归属验证；跨方向组合必须分别证明每个前提、边界转换与最终影响，不能用一端的成功推定另一端成立。同一根因/证据去重，明确归属及组合后的影响。`,
      acceptance,
    },
  }
}

const platformTaskGoalParts: Record<Exclude<TaskPlatform, 'ctf'>, Record<DirectionModule, TaskGoalParts>> = {
  android: buildTaskGoalParts(clientAndroid),
  windows: buildTaskGoalParts(clientWindows),
  linux: buildTaskGoalParts(clientLinux),
}

export function combineTaskGoal(purpose: string, acceptance: string): string {
  const left = purpose.trim()
  const right = acceptance.trim()
  if (left && right) return `${left}\n\n${right}`
  return left || right
}

export function taskGoalParts(platform?: string): Record<TaskModule, TaskGoalParts> {
  const source = platform === 'windows' || platform === 'linux' ? platformTaskGoalParts[platform] : platformTaskGoalParts.android
  return {
    backend: { ...source.backend },
    reverse: { ...source.reverse },
    both: { ...source.both },
    ctf: { purpose: ctfPurpose, acceptance: ctfAcceptance },
  }
}

export function taskGoalDefaults(platform?: string): Record<TaskModule, string> {
  const parts = taskGoalParts(platform)
  return {
    backend: combineTaskGoal(parts.backend.purpose, parts.backend.acceptance),
    reverse: combineTaskGoal(parts.reverse.purpose, parts.reverse.acceptance),
    both: combineTaskGoal(parts.both.purpose, parts.both.acceptance),
    ctf: combineTaskGoal(parts.ctf.purpose, parts.ctf.acceptance),
  }
}

export function defaultTaskGoal(module: TaskModule, platform?: string): string {
  return taskGoalDefaults(platform)[module]
}

export const taskGoalAcceptanceMarker = '【共同验收与交付】'

export function splitTaskGoal(value: string): TaskGoalParts {
  const index = value.indexOf(taskGoalAcceptanceMarker)
  if (index < 0) return { purpose: value.trim(), acceptance: '' }
  return { purpose: value.slice(0, index).trim(), acceptance: value.slice(index).trim() }
}

// Legacy/default export remains the Android set used before platform-specific goals.
export const defaultTaskGoals: Record<TaskModule, string> = taskGoalDefaults('android')
