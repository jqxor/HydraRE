import {Icon} from './Icon'
import DeviceMirror from './DeviceMirror'
import './mirror.css'

export default function MirrorPage() {
  const standalone = new URLSearchParams(window.location.search).get('standalone') === '1'
  const openWindow = () => {
    const bridge = (window as typeof window & { hydrareDesktop?: { openMirrorWindow?: () => Promise<void> } }).hydrareDesktop
    if (bridge?.openMirrorWindow) { void bridge.openMirrorWindow(); return }
    window.open('/?standalone=1#mirror', 'hydrare-mirror', 'popup,width=480,height=920')
  }
  return <>
    <div className="page-heading"><div><div className="eyebrow">DEVICE MIRROR</div><h1>设备投屏</h1><p>查看在线 Android 设备的实时画面，直接在画面上点击、滑动和输入。</p></div><div className="page-actions">{!standalone && <button type="button" className="button" onClick={openWindow}><Icon name="arrow" size={15}/>独立投屏窗口</button>}<span className="mirror-badge"><Icon name="phone" size={15}/>截图轮询 · 约 1.2 秒/帧</span></div></div>
    <section className="panel mirror-panel" aria-label="设备投屏操作">
      <div className="mirror-panel-head"><div><h2>投屏操作</h2><p>选择设备后读取画面。点击画面即点击设备，拖动即滑动；不写入任务证据。</p></div></div>
      <DeviceMirror/>
    </section>
  </>
}
