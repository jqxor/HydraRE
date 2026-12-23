import {createContext, useCallback, useContext, useEffect, useId, useMemo, useRef, useState, type ReactNode} from 'react'
import {Icon} from './Icon'
import './workbench-section.css'

type SectionMeta = {
  id: string
  title: string
  description?: string
  keywords: string[]
  defaultOpen: boolean
}

type WorkbenchSections = {
  page: string
  sections: SectionMeta[]
  query: string
  setQuery: (value: string) => void
  register: (meta: SectionMeta) => () => void
  isOpen: (meta: SectionMeta) => boolean
  toggle: (meta: SectionMeta) => void
  expandAll: () => void
  collapseAll: () => void
}

const SectionsContext = createContext<WorkbenchSections | null>(null)

function storageKey(page: string) {
  return `hydrare.sections.${page || 'default'}`
}

function readOpen(page: string): Record<string, boolean> {
  try {
    const raw = JSON.parse(localStorage.getItem(storageKey(page)) || '{}')
    return raw && typeof raw === 'object' ? raw : {}
  } catch {
    return {}
  }
}

function writeOpen(page: string, value: Record<string, boolean>) {
  try { localStorage.setItem(storageKey(page), JSON.stringify(value)) } catch { /* storage can be unavailable */ }
}

function normalise(value: string) {
  return value.toLocaleLowerCase().trim()
}

function matches(meta: SectionMeta, query: string) {
  const needle = normalise(query)
  if (!needle) return true
  const haystack = normalise(`${meta.title} ${meta.description || ''} ${meta.keywords.join(' ')}`)
  return needle.split(/\s+/).every(word => haystack.includes(word))
}

export function WorkbenchProvider({page, children}:{page:string;children:ReactNode}) {
  const [open, setOpen] = useState<Record<string, boolean>>(() => readOpen(page))
  const [sections, setSections] = useState<SectionMeta[]>([])
  const [query, setQuery] = useState('')
  useEffect(() => {
    setOpen(readOpen(page))
    setQuery('')
  }, [page])
  const register = useCallback((meta: SectionMeta) => {
    setSections(previous => {
      const next = previous.filter(item => item.id !== meta.id)
      next.push(meta)
      return next.sort((a, b) => a.title.localeCompare(b.title, 'zh-CN'))
    })
    return () => setSections(previous => previous.filter(item => item.id !== meta.id))
  }, [])
  const isOpen = useCallback((meta: SectionMeta) => {
    const needle = query.trim()
    if (needle && sections.some(section => matches(section, needle))) return matches(meta, needle)
    return open[meta.id] ?? meta.defaultOpen
  }, [open, query, sections])
  const toggle = useCallback((meta: SectionMeta) => {
    if (query.trim()) setQuery('')
    setOpen(previous => {
      const value = !(previous[meta.id] ?? meta.defaultOpen)
      const next = {...previous, [meta.id]: value}
      writeOpen(page, next)
      return next
    })
  }, [page, query])
  const expandAll = useCallback(() => {
    const next = Object.fromEntries(sections.map(section => [section.id, true]))
    setOpen(next); writeOpen(page, next); setQuery('')
  }, [page, sections])
  const collapseAll = useCallback(() => {
    const next = Object.fromEntries(sections.map(section => [section.id, false]))
    setOpen(next); writeOpen(page, next); setQuery('')
  }, [page, sections])
  const value = useMemo(() => ({page, sections, query, setQuery, register, isOpen, toggle, expandAll, collapseAll}), [page, sections, query, register, isOpen, toggle, expandAll, collapseAll])
  return <SectionsContext.Provider value={value}>{children}</SectionsContext.Provider>
}

export function useWorkbenchSections() {
  return useContext(SectionsContext)
}

function slug(value: string) {
  const cleaned = value.toLocaleLowerCase().replace(/[^a-z0-9\u4e00-\u9fff]+/g, '-').replace(/^-|-$/g, '')
  return cleaned || 'section'
}

export function WorkbenchSection({id, title, description, action, children, defaultOpen=true, keywords=[], className='', ariaLabel}:{id?:string;title:string;description?:ReactNode;action?:ReactNode;children:ReactNode;defaultOpen?:boolean;keywords?:string[];className?:string;ariaLabel?:string}) {
  const context = useWorkbenchSections()
  const generated = useId().replace(/:/g, '')
  const sectionId = id || `${slug(title)}-${generated}`
  const bodyId = `${sectionId}-body`
  const [localOpen, setLocalOpen] = useState(defaultOpen)
  const descriptionText = typeof description === 'string' ? description : undefined
  const keywordKey = keywords.join('\n')
  const register = context?.register
  const meta = useMemo<SectionMeta>(() => ({
    id: sectionId,
    title,
    description: descriptionText,
    keywords: keywordKey ? keywordKey.split('\n') : [],
    defaultOpen,
  }), [sectionId, title, descriptionText, keywordKey, defaultOpen])
  useEffect(() => {
    if (!register) return
    return register(meta)
  }, [register, meta])
  const open = context ? context.isOpen(meta) : localOpen
  const toggle = () => {
    if (context) context.toggle(meta)
    else setLocalOpen(value => !value)
  }
  return <section className={`panel workbench-section ${className}`} data-section-id={sectionId} aria-label={ariaLabel}>
    <div className="panel-heading workbench-section-heading">
      <div>
        <h2><button type="button" className="workbench-section-toggle" aria-expanded={open} aria-controls={bodyId} onClick={toggle}>{title}<Icon name="chevron" size={15}/></button></h2>
        {description && <p>{description}</p>}
      </div>
      {action && <div className="panel-actions" role="group" aria-label={`${title}操作`}>{action}</div>}
    </div>
    <div className="workbench-section-body" id={bodyId} hidden={!open}>{children}</div>
  </section>
}

export function WorkbenchSearch() {
  const context = useWorkbenchSections()
  const [focused, setFocused] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  useEffect(() => {
    const shortcut = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key.toLocaleLowerCase() === 'k') {
        if (event.defaultPrevented) return
        event.preventDefault()
        input.current?.focus()
      }
    }
    document.addEventListener('keydown', shortcut)
    return () => document.removeEventListener('keydown', shortcut)
  }, [])
  if (!context) return null
  const query = context.query.trim()
  const results = query ? context.sections.filter(section => matches(section, query)) : []
  const openResult = (section: SectionMeta) => {
    context.setQuery('')
    window.setTimeout(() => {
      const element = document.querySelector<HTMLElement>(`[data-section-id="${section.id}"]`)
      const toggle = element?.querySelector<HTMLButtonElement>('.workbench-section-toggle')
      if (toggle?.getAttribute('aria-expanded') === 'false') toggle.click()
      element?.scrollIntoView({behavior:'smooth', block:'start'})
      toggle?.focus()
    }, 0)
  }
  return <div className={`workbench-section-search ${focused ? 'is-focused' : ''}`} role="search" aria-label="功能块搜索">
    <div className="workbench-section-search-row">
      <Icon name="search" size={16}/>
      <input ref={input} aria-label="搜索功能块" placeholder="搜索功能块：投屏、设备、流量、模型、证据…" value={context.query}
        onFocus={() => setFocused(true)} onBlur={() => window.setTimeout(() => setFocused(false), 120)}
        onChange={event => context.setQuery(event.target.value)}
        onKeyDown={event => {
          if (event.key === 'Escape') { context.setQuery(''); input.current?.blur() }
          if (event.key === 'Enter' && results[0]) { event.preventDefault(); openResult(results[0]) }
        }}/>
      <span className="workbench-section-search-count">{query ? `${results.length} 个匹配` : `${context.sections.length} 个功能块`}</span>
      <button type="button" className="workbench-section-action" onClick={context.expandAll}>全部展开</button>
      <button type="button" className="workbench-section-action" onClick={context.collapseAll}>全部收起</button>
    </div>
    {query && <div className="workbench-section-results" role="listbox" aria-label="匹配的功能块">
      {results.map(section => <button type="button" key={section.id} role="option" aria-selected="false" onMouseDown={event => event.preventDefault()} onClick={() => openResult(section)}>
        <span><strong>{section.title}</strong>{section.description && <small>{section.description}</small>}</span><Icon name="arrow" size={14}/>
      </button>)}
      {!results.length && <p>没有匹配的功能块。换个关键词试试。</p>}
    </div>}
  </div>
}
