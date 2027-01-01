import type {Task} from './types'
export default function ValidationWaitingUser({task,busy,onMutate}:{task:Task;busy:boolean;onMutate:(path:string,body:unknown,message:string)=>Promise<unknown>}){
 const gateReason=task.validation?.login_gate?.reason||''
 const login=!task.goal_review||/登录|账号/.test(task.goal_review.summary)||/登录|账号/.test(gateReason)
 if(task.status!=='waiting_user')return null
 const prep=task.login_preparation
 const prepStatus=prep?.status||''
 const loginActive=['preparing','awaiting_login','confirming'].includes(prepStatus)
 const awaitingLogin=prep?.mode==='install'&&prepStatus==='awaiting_login'
 const loginReady=prep?.mode==='install'&&prepStatus==='ready'
 return <section className="panel" aria-label="验证等待人工登录"><header><h2>{login?'验证等待人工登录':'验证等待人工条件'}</h2><span className="type-tag">等待人工确认</span></header><p>{task.goal_review?.summary||gateReason||'宿主未取得本任务的登录准备，请在设备完成登录后确认。'}等待期间不调用验证模型，也不占用任务执行位置。</p>{login&&<p className="field-hint">静态分析已完成。若动态验证需要账号，可在此申请登录态：宿主会安装并打开 App，请在任务设备上登录自有测试账号后确认。若本次不提供登录态，可只继续无需登录的验证；依赖账号的候选由宿主保留为受阻。</p>}{prep?.error&&<p role="alert" className="field-error">{prep.error}</p>}<div className="button-group">
  {login&&loginActive&&<button className="button" disabled={busy} onClick={()=>void onMutate(`/api/tasks/${task.id}/login`,{mode:'skip'},'已取消登录准备，临时环境正在恢复')}>取消登录准备</button>}
  {login&&awaitingLogin
   ?<button className="button primary" disabled={busy} onClick={()=>void onMutate(`/api/tasks/${task.id}/login/confirm`,{},'已确认人工登录，继续验证')}>我已在设备登录，继续验证</button>
   :login&&!loginActive&&!loginReady
    ?<button className="button primary" disabled={busy} onClick={()=>void onMutate(`/api/tasks/${task.id}/validation/login`,{decision:'prepare_login'},'正在安装并打开 App，请在设备上登录后确认')}>申请登录态并打开 App</button>
    :<button className="button primary" disabled={busy} onClick={()=>void onMutate(`/api/tasks/${task.id}/validation/login`,{decision:'confirmed'},'已记录人工登录确认，继续验证')}>{login?'我已在设备登录，继续验证':'条件已满足，继续验证'}</button>}
  {login&&!loginActive&&<button className="button" disabled={busy} onClick={()=>void onMutate(`/api/tasks/${task.id}/validation/login`,{decision:'continue_without_login'},'仅继续无需登录的验证，账号依赖项保持受阻')}>本次不提供登录态</button>}
 </div></section>
}
