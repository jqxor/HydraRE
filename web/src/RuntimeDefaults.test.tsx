import {fireEvent,render,screen,waitFor} from '@testing-library/react'
import {afterEach,expect,it,vi} from 'vitest'
import RuntimeDefaults from './RuntimeDefaults'
import type {DefaultsStatus} from './RuntimeSettings'

afterEach(()=>vi.unstubAllGlobals())

const base:DefaultsStatus={version:32,jadx_cli_ready:false,toolchain:{tools:[]},items:[]}

it('shows the Docker tool environment instead of a host tool directory',()=>{
 render(<RuntimeDefaults status={{...base,tools_directory:'/fixture/work/tools',tools_directory_available:true}} busy={false} onDetect={vi.fn()} onEdit={vi.fn()}/>)
 expect(screen.getByRole('region',{name:'Docker 工具环境'})).toBeVisible()
 expect(screen.getByText('hydrare-toolbox:local')).toBeVisible()
 expect(screen.queryByText('/fixture/work/tools')).not.toBeInTheDocument()
 expect(screen.queryByRole('button',{name:'加入系统 PATH'})).not.toBeInTheDocument()
})

it('copies the Docker launch command',async()=>{
 const writeText=vi.fn(async()=>{})
 vi.stubGlobal('navigator',{...navigator,clipboard:{writeText}})
 render(<RuntimeDefaults status={base} busy={false} onDetect={vi.fn()} onEdit={vi.fn()}/>)
 fireEvent.click(screen.getByRole('button',{name:'复制启动命令'}))
 await waitFor(()=>expect(writeText).toHaveBeenCalledWith('docker compose -f docker/toolbox/compose.yml run --rm toolbox "jadx --version"'))
 expect(await screen.findByText('Docker 启动命令已复制')).toBeVisible()
})

it('lists missing built-in defaults without host-tool install instructions',()=>{
 render(<RuntimeDefaults busy={false} onDetect={vi.fn()} onEdit={vi.fn()} progress={[{phase:'complete',message:'配置结束',completed:1,total:1,missing_tools:[{id:'frida',name:'frida',available:false,diagnostic:'host tool path'}]}]}/>)
 expect(screen.queryByText('宿主工具缺项（按任务需要配置）：')).not.toBeInTheDocument()
 expect(screen.queryByText('host tool path')).not.toBeInTheDocument()
})
