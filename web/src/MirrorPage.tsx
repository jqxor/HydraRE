import {Icon} from './Icon'
import DeviceMirror from './DeviceMirror'
import './mirror.css'

export default function MirrorPage() {
  const params = new URLSearchParams(window.location.search)
  const standalone = params.get('standalone') === '1'
  const initialSerial = params.get('serial') || ''
  const openWindow = () => {
    const bridge = (window as typeof window & { hydrareDesktop?: { openMirrorWindow?: () => Promise<void> } }).hydrareDesktop
    if (bridge?.openMirrorWindow) { void bridge.openMirrorWindow(); return }
    window.open('/?standalone=1#mirror', 'hydrare-mirror', 'popup,width=480,height=920')
  }
  return <>
    <div className="page-heading"><div><div className="eyebrow">DEVICE MIRROR</div><h1>设备投屏</h1></div><div className="page-actions">{!standalone && <button type="button" className="button" onClick={openWindow}><Icon name="arrow" size={15}/>独立投屏窗口</button>}</div></div>
    <section className="panel mirror-panel" aria-label="设备投屏操作">
      <div className="mirror-panel-head"><div><h2>投屏操作</h2></div></div>
      <DeviceMirror initialSerial={initialSerial}/>
    </section>
  </>
}
