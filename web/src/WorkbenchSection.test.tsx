import {fireEvent,render,screen,within} from '@testing-library/react'
import {expect,it} from 'vitest'
import {WorkbenchProvider,WorkbenchSearch,WorkbenchSection} from './WorkbenchSection'

function Example() {
  return <WorkbenchProvider page="test">
    <WorkbenchSearch/>
    <WorkbenchSection title="设备投屏" description="镜像与触控"><p>投屏内容</p></WorkbenchSection>
    <WorkbenchSection title="流量审计" keywords={['http', 'https']}><p>流量内容</p></WorkbenchSection>
  </WorkbenchProvider>
}

it('searches sections and expands only matching blocks', () => {
  render(<Example/>)
  const input = screen.getByRole('textbox', {name:'搜索功能块'})
  const mirror = document.querySelector<HTMLElement>('[data-section-id]')!
  const toggle = within(mirror).getByRole('button', {name:/设备投屏/})
  expect(toggle).toHaveAttribute('aria-expanded', 'true')

  fireEvent.change(input, {target:{value:'投屏'}})
  const sections = Array.from(document.querySelectorAll<HTMLElement>('[data-section-id]'))
  const mirrorSection = sections.find(section => section.textContent?.includes('设备投屏'))!
  const trafficSection = sections.find(section => section.textContent?.includes('流量审计'))!
  expect(within(mirrorSection).getByRole('button',{name:/设备投屏/})).toHaveAttribute('aria-expanded','true')
  expect(within(trafficSection).getByRole('button',{name:/流量审计/})).toHaveAttribute('aria-expanded','false')
  expect(screen.getByText('1 个匹配')).toBeInTheDocument()

  fireEvent.change(input, {target:{value:''}})
  expect(screen.getByRole('button',{name:'全部收起'})).toBeInTheDocument()
  fireEvent.click(screen.getByRole('button',{name:'全部收起'}))
  expect(within(trafficSection).getByRole('button',{name:/流量审计/})).toHaveAttribute('aria-expanded','false')
  expect(within(mirrorSection).getByRole('button',{name:/设备投屏/})).toHaveAttribute('aria-expanded','false')
})
