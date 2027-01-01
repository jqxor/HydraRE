import {useEffect,useState,type ChangeEvent} from 'react'
import {api} from './api'
import type {Task} from './types'

type ProviderOption={id:string;name:string;model:string;enabled:boolean;credential_configured?:boolean}

export default function TaskProviderSwitch({task,busy,onMutate}:{task:Task;busy:boolean;onMutate:(path:string,body:unknown,message:string)=>Promise<unknown>}){
 const [providers,setProviders]=useState<ProviderOption[]>([])
 const [loaded,setLoaded]=useState(false)
 useEffect(()=>{
  let alive=true
  setLoaded(false)
  api<{providers?:ProviderOption[]}>('/api/runtime/config').then(value=>{
   if(!alive)return
   setProviders(Array.isArray(value.providers)?value.providers:[])
  }).catch(()=>{if(alive)setProviders([])}).finally(()=>{if(alive)setLoaded(true)})
  return()=>{alive=false}
 },[])
 if(!loaded||providers.length===0)return null
 const main=task.runtime?.provider
 const current=task.runtime?.selection?.provider_id||task.client_runtime?.selection?.provider_id||''
 const options=providers.map(item=>({...item,available:item.enabled&&item.credential_configured!==false}))
 if(current&&!options.some(item=>item.id===current))options.unshift({id:current,name:main?.name||current,model:main?.model||'',enabled:false,credential_configured:false,available:false})
 const editable=!busy&&task.status!=='deleting'&&task.status!=='completed'
 async function change(event:ChangeEvent<HTMLSelectElement>){
  const providerId=event.target.value
  if(!providerId||providerId===current)return
  await onMutate(`/api/tasks/${encodeURIComponent(task.id)}/provider`,{provider_id:providerId},task.status==='running'?'模型供应商已切换，当前回合将自动重启':'模型供应商已切换')
 }
 return <label className="task-provider-switch" title="切换任务模型供应商；运行中的回合会自动重启并沿用当前任务上下文"><span>供应商</span><select aria-label="任务模型供应商" value={current} disabled={!editable} onChange={event=>void change(event)}>{!current&&<option value="" disabled>选择 Provider</option>}{options.map(item=><option key={item.id} value={item.id} disabled={!item.available}>{item.name} · {item.model}{!item.available?'（不可用）':''}</option>)}</select></label>
}
