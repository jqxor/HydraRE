import {fireEvent,render,screen,waitFor} from '@testing-library/react'
import {expect,it,vi} from 'vitest'
import TaskProviderSwitch from './TaskProviderSwitch'
import type {Task} from './types'

const task={
 id:'task-one',status:'running',mode:'native',
 runtime:{selection:{provider_id:'p1',agent_id:'server-lead',network:true},provider:{name:'主 Provider',model:'m1'}},
} as unknown as Task

it('switches the task provider from the task detail control',async()=>{
 const fetcher=vi.fn(async()=>({ok:true,json:async()=>({providers:[
  {id:'p1',name:'主 Provider',model:'m1',enabled:true,credential_configured:true},
  {id:'p2',name:'备用 Provider',model:'m2',enabled:true,credential_configured:true},
  {id:'off',name:'停用 Provider',model:'m3',enabled:false,credential_configured:true},
 ]})}) as Response)
 vi.stubGlobal('fetch',fetcher)
 const mutate=vi.fn(async()=>({}))
 render(<TaskProviderSwitch task={task} busy={false} onMutate={mutate}/>)
 const select=await screen.findByRole('combobox',{name:'任务模型供应商'}) as HTMLSelectElement
 expect(select.value).toBe('p1')
 expect(screen.getByRole('option',{name:/停用 Provider/})).toBeDisabled()
 fireEvent.change(select,{target:{value:'p2'}})
 await waitFor(()=>expect(mutate).toHaveBeenCalledWith('/api/tasks/task-one/provider',{provider_id:'p2'},expect.stringContaining('模型供应商已切换')))
})
