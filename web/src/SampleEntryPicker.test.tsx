import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import SampleEntryPicker from './SampleEntryPicker'

const samples = [
  { id: 'apk-1', name: 'alpha.apk', platform: 'android', size: 2048, sha256: 'a', package_name: 'com.example.alpha', version_name: '1.0', source: 'runtime_capture', created_at: '2026-10-21T00:00:00Z' },
  { id: 'apk-2', name: 'beta.apk', platform: 'android', size: 10, sha256: 'b', created_at: '2026-10-21T00:00:00Z' }
]

afterEach(() => { vi.unstubAllGlobals() })

describe('sample entry picker', () => {
  it('uses Enter in search to choose a sample without submitting the task',()=>{
    const submit=vi.fn(event=>event.preventDefault()),onChange=vi.fn()
    render(<form onSubmit={submit}><SampleEntryPicker samples={samples} value="" onChange={onChange} label="测试样本"/></form>)
    fireEvent.click(screen.getByRole('button',{name:'从样本库选择样本'}))
    fireEvent.change(screen.getByLabelText('搜索样本'),{target:{value:'beta'}})
    fireEvent.keyDown(screen.getByLabelText('搜索样本'),{key:'Enter'})
    expect(onChange).toHaveBeenCalledWith('sample:apk-2')
    expect(submit).not.toHaveBeenCalled()
  })
  it('shows all stored samples regardless of platform or extension and searches metadata',()=>{
    render(<SampleEntryPicker samples={[...samples,{...samples[0],id:'ios',name:'ios.ipa',platform:'ios',version_name:'2.0',package_name:undefined,sha256:'c'},{...samples[0],id:'image',name:'firmware.img',platform:'firmware',version_name:'3.0',package_name:undefined,sha256:'d'},{...samples[0],id:'binary',name:'archive.zip',platform:'binary',version_name:'4.0',package_name:undefined,sha256:'e'},{...samples[0],id:'noext',name:'sample',platform:'binary',version_name:undefined,package_name:undefined,sha256:'f'}]} value="" onChange={vi.fn()} label="测试样本"/>)
    fireEvent.click(screen.getByRole('button',{name:'从样本库选择样本'}))
    expect(screen.getAllByRole('option')).toHaveLength(6)
    fireEvent.change(screen.getByLabelText('搜索样本'),{target:{value:'1.0'}})
    expect(screen.getAllByRole('option')).toHaveLength(1)
    expect(screen.getByRole('option',{name:/alpha\.apk/})).toBeInTheDocument()
  })

  it('supports arrow keys and Escape without closing the enclosing dialog',()=>{
    const outer=vi.fn()
    render(<div onKeyDown={outer}><SampleEntryPicker samples={samples} value="" onChange={vi.fn()} label="测试样本"/></div>)
    const trigger=screen.getByRole('button',{name:'从样本库选择样本'})
    fireEvent.click(trigger)
    const input=screen.getByLabelText('搜索样本')
    expect(input).toHaveFocus()
    fireEvent.keyDown(input,{key:'ArrowDown'})
    expect(screen.getAllByRole('option')[0]).toHaveFocus()
    fireEvent.keyDown(document.activeElement!,{key:'ArrowDown'})
    expect(screen.getAllByRole('option')[1]).toHaveFocus()
    fireEvent.keyDown(document.activeElement!,{key:'Home'})
    expect(screen.getAllByRole('option')[0]).toHaveFocus()
    outer.mockClear()
    fireEvent.keyDown(document.activeElement!,{key:'Escape'})
    expect(outer).not.toHaveBeenCalled()
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument()
    expect(trigger).toHaveFocus()
  })
  it('opens the library, filters and selects a sample', () => {
    const onChange = vi.fn()
    render(<SampleEntryPicker samples={samples} value="" onChange={onChange} label="测试样本"/>)
    expect(screen.getByText('必选')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: '从样本库选择样本' }))
    expect(screen.getByRole('listbox', { name: '测试样本列表' })).toBeInTheDocument()
    expect(screen.getAllByRole('option')).toHaveLength(2)
    fireEvent.change(screen.getByLabelText('搜索样本'), { target: { value: 'alpha' } })
    expect(screen.getAllByRole('option')).toHaveLength(1)
    fireEvent.click(screen.getByRole('option', { name: /alpha\.apk/ }))
    expect(onChange).toHaveBeenCalledWith('sample:apk-1')
    expect(screen.queryByRole('listbox', { name: '测试样本列表' })).not.toBeInTheDocument()
  })

  it('shows a hint when the library has no samples', () => {
    render(<SampleEntryPicker samples={[]} value="" onChange={vi.fn()} label="测试样本"/>)
    fireEvent.click(screen.getByRole('button', { name: '从样本库选择样本' }))
    expect(screen.getByText('暂无可选样本')).toBeInTheDocument()
  })

  it('shows folder and drag-drop controls directly in the sample picker before opening the library', () => {
    render(<SampleEntryPicker samples={[]} value="" onChange={vi.fn()} label="测试样本"/>)
    expect(screen.getByText('拖入文件或文件夹到这里')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '打开文件夹' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '选择文件' })).toBeInTheDocument()
    expect(screen.getByLabelText('打开文件夹载入样本')).toHaveAttribute('webkitdirectory')
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument()
  })

  it('opens a folder and uploads every selected file without extension or platform filtering, then lists them', async () => {
    const onChange = vi.fn(), onSamplesChanged = vi.fn()
    const fetchMock = vi.fn(async (_path: string, init?: RequestInit) => {
      const file = (init?.body as FormData).get('file') as File
      return { ok: true, json: async () => ({ id: `upload-${file.name}`, name: file.name, platform: 'binary', size: file.size, sha256: 'a'.repeat(64), created_at: '2026-12-26T00:00:00Z' }) } as Response
    })
    vi.stubGlobal('fetch', fetchMock)
    render(<SampleEntryPicker samples={[]} value="" onChange={onChange} label="测试样本" onSamplesChanged={onSamplesChanged}/>)
    fireEvent.click(screen.getByRole('button', { name: '从样本库选择样本' }))
    const folder = screen.getByLabelText('打开文件夹载入样本')
    expect(folder).toHaveAttribute('webkitdirectory')
    const fileInput = screen.getByLabelText('选择本地样本文件')
    expect(fileInput).not.toHaveAttribute('accept')
    fireEvent.change(folder, { target: { files: [new File(['exe'], 'app.exe'), new File(['dll'], 'core.dll'), new File(['txt'], 'notes.txt'), new File(['blob'], 'payload-no-extension')] } })
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(4))
    expect(fetchMock.mock.calls.every(([path, init]) => path === '/api/samples' && init?.method === 'POST' && init?.body instanceof FormData)).toBe(true)
    expect(onSamplesChanged).toHaveBeenCalledTimes(1)
    expect(await screen.findByRole('option', { name: /app\.exe/ })).toBeInTheDocument()
    expect(screen.getByRole('option', { name: /core\.dll/ })).toBeInTheDocument()
    expect(screen.getByRole('option', { name: /notes\.txt/ })).toBeInTheDocument()
    expect(screen.getByRole('option', { name: /payload-no-extension/ })).toBeInTheDocument()
    expect(screen.getByText(/已载入 4 个样本/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('option', { name: /notes\.txt/ }))
    expect(onChange).toHaveBeenCalledWith('sample:upload-notes.txt')
  })

  it('accepts dropped local files and selects a single uploaded sample', async () => {
    const onChange = vi.fn(), onSamplesChanged = vi.fn()
    const fetchMock = vi.fn(async () => ({ ok: true, json: async () => ({ id: 'win-tool', name: 'tool.exe', platform: 'binary', size: 3, sha256: 'b'.repeat(64), created_at: '2026-12-26T00:00:00Z' }) }) as Response)
    vi.stubGlobal('fetch', fetchMock)
    const view = render(<SampleEntryPicker samples={[]} value="" onChange={onChange} label="测试样本" onSamplesChanged={onSamplesChanged}/>)
    fireEvent.click(screen.getByRole('button', { name: '从样本库选择样本' }))
    const picker = screen.getByText('拖入文件或文件夹到这里').closest('.sample-entry-picker') as HTMLElement
    const file = new File(['exe'], 'tool.exe')
    const dataTransfer = { types: ['Files'], files: [file], items: [] }
    fireEvent.dragEnter(picker, { dataTransfer })
    expect(picker).toHaveClass('is-dragging')
    fireEvent.dragOver(picker, { dataTransfer })
    fireEvent.drop(picker, { dataTransfer })
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1))
    expect(onSamplesChanged).toHaveBeenCalledTimes(1)
    expect(onChange).toHaveBeenCalledWith('sample:win-tool')
    await waitFor(() => expect(screen.queryByRole('listbox', { name: '测试样本列表' })).not.toBeInTheDocument())
    view.rerender(<SampleEntryPicker samples={[]} value="sample:win-tool" onChange={onChange} label="测试样本" onSamplesChanged={onSamplesChanged}/>)
    expect(screen.getByText('tool.exe')).toBeInTheDocument()
  })

  it('renders the selected chip, reopens the list and clears the choice', () => {
    const onChange = vi.fn()
    const view = render(<SampleEntryPicker samples={samples} value="sample:apk-1" onChange={onChange} label="测试样本"/>)
    expect(screen.getByText('alpha.apk')).toBeInTheDocument()
    expect(screen.getByText(/com\.example\.alpha/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: '更换' }))
    expect(screen.getByRole('listbox', { name: '测试样本列表' })).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: '清除测试样本' }))
    expect(onChange).toHaveBeenCalledWith('')
    view.rerender(<SampleEntryPicker samples={samples} value="" onChange={onChange} label="测试样本"/>)
    expect(screen.queryByText('alpha.apk')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: '从样本库选择样本' })).toBeInTheDocument()
  })
})
