import {fireEvent,render,screen,waitFor} from '@testing-library/react'
import {afterEach,expect,it,vi} from 'vitest'
import RuntimeDefaults from './RuntimeDefaults'
import type {DefaultsStatus} from './RuntimeSettings'

afterEach(()=>vi.unstubAllGlobals())

const base:DefaultsStatus={version:32,jadx_cli_ready:false,toolchain:{tools:[]},items:[]}
const response=(body:unknown)=>({ok:true,status:200,json:async()=>body}) as Response
function mockToolbox(initial={configured:false,running:false,image:'hydrare-toolbox:local'}, configured={configured:true,running:false,image:'hydrare-toolbox:local'}, started={configured:true,running:true,image:'hydrare-toolbox:local'}) {
 const fetcher=vi.fn(async(path:string,init?:RequestInit)=>{
  if(path==='/api/runtime/toolbox'&&!init?.method)return response(initial)
  if(path==='/api/runtime/toolbox/configure')return response(configured)
  if(path==='/api/runtime/toolbox/start')return response(started)
  return response({})
 })
 vi.stubGlobal('fetch',fetcher)
 return fetcher
}

it('shows the Docker tool environment instead of a host tool directory',()=>{
 mockToolbox()
 render(<RuntimeDefaults status={{...base,tools_directory:'/fixture/work/tools',tools_directory_available:true}} busy={false} onDetect={vi.fn()} onEdit={vi.fn()}/>)
 expect(screen.getByRole('region',{name:'Docker 工具环境'})).toBeVisible()
 expect(screen.getByLabelText('反编译链')).toBeVisible()
 expect(screen.getByText('hydrare-toolbox:local')).toBeVisible()
 expect(screen.queryByText('/fixture/work/tools')).not.toBeInTheDocument()
 expect(screen.queryByRole('button',{name:'加入系统 PATH'})).not.toBeInTheDocument()
})

it('configures the toolbox once and then starts it with an environment check',async()=>{
 const fetcher=mockToolbox()
 const onEnvironmentCheck=vi.fn()
 render(<RuntimeDefaults status={base} busy={false} onDetect={vi.fn()} onEdit={vi.fn()} onEnvironmentCheck={onEnvironmentCheck}/>)
 await waitFor(()=>expect(fetcher).toHaveBeenCalledWith('/api/runtime/toolbox',expect.objectContaining({})))
 fireEvent.click(screen.getByRole('button',{name:'首次自动配置'}))
 expect(await screen.findByText('Docker 工具环境已配置，可以一键启动并检测。')).toBeVisible()
 fireEvent.click(screen.getByRole('button',{name:'一键启动 + 环境检测'}))
 await waitFor(()=>expect(onEnvironmentCheck).toHaveBeenCalledOnce())
 expect(await screen.findByText('Docker 工具环境已启动，正在检测工具版本…')).toBeVisible()
})

it('lists missing built-in defaults without host-tool install instructions',()=>{
 mockToolbox()
 render(<RuntimeDefaults busy={false} onDetect={vi.fn()} onEdit={vi.fn()} progress={[{phase:'complete',message:'配置结束',completed:1,total:1,missing_tools:[{id:'frida',name:'frida',available:false,diagnostic:'host tool path'}]}]}/>)
 expect(screen.queryByText('宿主工具缺项（按任务需要配置）：')).not.toBeInTheDocument()
 expect(screen.queryByText('host tool path')).not.toBeInTheDocument()
})
