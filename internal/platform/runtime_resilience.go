package platform

// resilientExecutionPolicy is appended to every task role's instructions. It
// makes retry/offline-first behavior explicit so agents neither stop on a
// transient upstream/remote error nor ask the user before finishing local work.
func resilientExecutionPolicy() string {
	return `

## 卡住自动重试与离线优先（平台强制规则）
- 只有用户显式暂停或取消任务才会停止。模型/上游服务错误、限流、超时、断网由宿主自动退避重试；你不要把这类临时失败当作任务结论，不要自行暂停或把任务停在 blocked。
- 远程靶机、接口、DNS、连接或登录态不可用时，绝不要什么都不做或直接 blocked 停住：先把可离线推进的工作做完——逆向/静态分析、样本分析、代码审计、协议或格式还原、本地复现、利用脚本、本地验证环境与证据整理。按退避间隔复测远程连通性，不要在无变化时快速空转。
- 只有本地能做的都完成后仍缺远端靶机、账号或登录态时，才向用户明确申请：goal_review.status 写 waiting_user（或按任务输出契约在 summary/dynamic_validation.detail 中明确写出申请），next_actions 写清已完成的本地工作、需要的靶机地址/账号/登录操作与解除条件。不要在本地还能推进时以“远程连不上/没有登录”为理由停下来。
- 工具调用失败或网络暂时不可用时先换离线路径、本地替代工具或已有材料；保留脚本、证据、断点与续接说明，让下一次自动重试可以直接继续，而不是从头探索。
`
}
