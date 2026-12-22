import {UIDisclosure} from './UIDisclosure'
import {useEffect,useState,type FormEvent} from 'react'
import {api} from './api'
import {ActionButton as Button,IntegrationError} from './IntegrationUI'

type Limits={agent_concurrency:number;subagent_concurrency:number;tool_concurrency:number;light_tool_concurrency:number;delegation_depth:number;delegation_grace_seconds:number;task_token_budget:number;tool_memory_mib:number}
const defaults:Limits={agent_concurrency:6,subagent_concurrency:4,tool_concurrency:2,light_tool_concurrency:3,delegation_depth:4,delegation_grace_seconds:600,task_token_budget:0,tool_memory_mib:6144}
function normalize(value:Limits):Limits{return {...value,subagent_concurrency:value.subagent_concurrency??defaults.subagent_concurrency,light_tool_concurrency:value.light_tool_concurrency??defaults.light_tool_concurrency,delegation_depth:value.delegation_depth??defaults.delegation_depth,delegation_grace_seconds:value.delegation_grace_seconds??defaults.delegation_grace_seconds,task_token_budget:value.task_token_budget??defaults.task_token_budget,tool_memory_mib:value.tool_memory_mib??defaults.tool_memory_mib}}
function valid(value:Limits){return Number.isInteger(value?.agent_concurrency)&&value.agent_concurrency>=1&&value.agent_concurrency<=16&&Number.isInteger(value?.subagent_concurrency)&&value.subagent_concurrency>=1&&value.subagent_concurrency<=16&&Number.isInteger(value?.delegation_depth)&&value.delegation_depth>=1&&value.delegation_depth<=8&&Number.isInteger(value?.delegation_grace_seconds)&&value.delegation_grace_seconds>=30&&value.delegation_grace_seconds<=3600&&Number.isInteger(value?.task_token_budget)&&value.task_token_budget>=0&&value.task_token_budget<=100000000&&Number.isInteger(value?.tool_concurrency)&&value.tool_concurrency>=1&&value.tool_concurrency<=8&&Number.isInteger(value.light_tool_concurrency)&&value.light_tool_concurrency>=1&&value.light_tool_concurrency<=4&&Number.isInteger(value.tool_memory_mib)&&value.tool_memory_mib>=4096&&value.tool_memory_mib<=65536}

export default function RuntimeLimitsSettings(){
 const [draft,setDraft]=useState<Limits>(defaults),[ready,setReady]=useState(false),[loading,setLoading]=useState(true),[busy,setBusy]=useState(false),[error,setError]=useState(''),[notice,setNotice]=useState('')
 async function load(){setLoading(true);setReady(false);setError('');try{const value=normalize(await api<Limits>('/api/runtime/limits'));if(!valid(value))throw new Error('并发配置响应无效');setDraft(value);setReady(true);setNotice('')}catch{setNotice('未能读取并发配置，请重新读取后保存。')}finally{setLoading(false)}}
 useEffect(()=>{void load()},[])
 async function save(event:FormEvent){event.preventDefault();setError('');setNotice('');if(!valid(draft)){setError('请输入范围内的整数');return}setBusy(true);try{const value=normalize(await api<Limits>('/api/runtime/limits',draft,'PUT'));if(!valid(value))throw new Error('保存响应无效，请重新读取并发配置');setDraft(value);setNotice('并发配置已保存。Agent 在下一次启动或恢复执行时生效，工具队列按新上限调度。')}catch(error){setError((error as Error).message)}finally{setBusy(false)}}
 return <UIDisclosure title="并发与资源调度" description="调整 Agent、工具并发与内存预算" meta={loading?'读取中…':ready?`${draft.agent_concurrency} Agent · ${draft.subagent_concurrency} 子 Agent · 深度 ${draft.delegation_depth}`:'待配置'} attention={!!error||!loading&&!ready}>
  <div className="ui-section-toolbar"><p className="field-hint">保存在当前工作空间，新启动或恢复任务时生效。</p><Button disabled={loading||busy} icon="refresh" onClick={()=>void load()}>重新读取并发配置</Button></div>
  <form className="runtime-form" aria-label="并发与资源调度" onSubmit={event=>void save(event)}>
   <div className="runtime-two">
    <label>Agent 并发上限<input type="number" min={1} max={16} step={1} required value={Number.isFinite(draft.agent_concurrency)?draft.agent_concurrency:''} disabled={!ready||busy} onChange={event=>setDraft({...draft,agent_concurrency:event.target.valueAsNumber})}/><span className="field-hint">1–16；主 Agent 与子 Agent 共享的模型并发，新启动或恢复时生效。</span></label>
    <label>子 Agent 并发上限<input type="number" min={1} max={16} step={1} required value={Number.isFinite(draft.subagent_concurrency)?draft.subagent_concurrency:''} disabled={!ready||busy} onChange={event=>setDraft({...draft,subagent_concurrency:event.target.valueAsNumber})}/><span className="field-hint">1–16；限制同时运行的委派 Agent，超出后排队。</span></label>
    <label>委派深度<input type="number" min={1} max={8} step={1} required value={Number.isFinite(draft.delegation_depth)?draft.delegation_depth:''} disabled={!ready||busy} onChange={event=>setDraft({...draft,delegation_depth:event.target.valueAsNumber})}/><span className="field-hint">1–8；子 Agent 可继续派生的层数，默认 4。</span></label>
    <label>委派等待上限（秒）<input type="number" min={30} max={3600} step={1} required value={Number.isFinite(draft.delegation_grace_seconds)?draft.delegation_grace_seconds:''} disabled={!ready||busy} onChange={event=>setDraft({...draft,delegation_grace_seconds:event.target.valueAsNumber})}/><span className="field-hint">30–3600；父 Agent 等待子 Agent 的上限，超时后任务可恢复。</span></label>
    <label>任务 token 预算<input type="number" min={0} max={100000000} step={1} required value={Number.isFinite(draft.task_token_budget)?draft.task_token_budget:''} disabled={!ready||busy} onChange={event=>setDraft({...draft,task_token_budget:event.target.valueAsNumber})}/><span className="field-hint">0 表示不限制；主 Agent 与所有子 Agent 共享该预算。</span></label>
    <label>逆向工具并发上限<input type="number" min={1} max={8} step={1} required value={Number.isFinite(draft.tool_concurrency)?draft.tool_concurrency:''} disabled={!ready||busy} onChange={event=>setDraft({...draft,tool_concurrency:event.target.valueAsNumber})}/><span className="field-hint">1–8；限制 JADX、apktool、DEX 反汇编等重型作业，仍受内存预算约束。</span></label>
    <label>轻量工具并发上限<input type="number" min={1} max={4} step={1} required value={draft.light_tool_concurrency} disabled={!ready||busy} onChange={event=>setDraft({...draft,light_tool_concurrency:event.target.valueAsNumber})}/><span className="field-hint">1–4；Manifest、签名、类索引和 native 字符串独立排队。</span></label>
    <label>工具内存预算（MiB）<input type="number" min={4096} max={65536} step={1} required value={draft.tool_memory_mib} disabled={!ready||busy} onChange={event=>setDraft({...draft,tool_memory_mib:event.target.valueAsNumber})}/><span className="field-hint">4096–65536；默认6144，同时运行的作业先预留预算再启动。</span></label>
   </div>
   <p className="field-hint">重型作业每个预留 4 GiB，轻量 Java 作业512 MiB，内置类索引64 MiB。预算限制作业准入，JVM 堆以外还有额外开销；降低上限会等待已有作业完成。</p>
   {error&&<IntegrationError>{error}</IntegrationError>}{notice&&<p role="status" className="field-hint">{notice}</p>}
   <div><Button type="submit" disabled={!ready||busy||loading}>{busy?'保存中…':'保存并发配置'}</Button></div>
  </form>
 </UIDisclosure>
}
