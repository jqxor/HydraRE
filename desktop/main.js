'use strict'

const { app, BrowserWindow, Menu, Tray, dialog, shell, session, ipcMain, nativeImage } = require('electron')
const { spawn, execFile } = require('node:child_process')
const { randomBytes } = require('node:crypto')
const net = require('node:net')
const fs = require('node:fs')
const path = require('node:path')

const APP_ID = 'com.hydrare.desktop'
app.setName('HydraRe')
const isDev = !app.isPackaged

let mainWindow = null
let tray = null
let sidecar = null
let sidecarLog = null
let dataDir = ''
let logsDir = ''
let quitting = false
let token = ''
let baseURL = ''

function appRoot() {
  return isDev ? path.resolve(__dirname, '..') : process.resourcesPath
}

function sidecarPath() {
  return isDev ? path.join(appRoot(), 'bin', 'hydrare.exe') : path.join(process.resourcesPath, 'hydrare.exe')
}

function webDir() {
  return isDev ? path.join(appRoot(), 'web', 'dist') : path.join(process.resourcesPath, 'web')
}

function iconPath() {
  return path.join(__dirname, 'assets', 'hydrare-mark.png')
}

function trayImage() {
  const image = nativeImage.createFromPath(iconPath())
  return image.isEmpty() ? image : image.resize({ width: 32, height: 32 })
}

function delay(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

function findFreePort() {
  return new Promise((resolve, reject) => {
    const server = net.createServer()
    server.unref()
    server.once('error', reject)
    server.listen(0, '127.0.0.1', () => {
      const port = server.address().port
      server.close(() => resolve(port))
    })
  })
}

function writeLog(line) {
  if (!sidecarLog) return
  try { sidecarLog.write(line.endsWith('\n') ? line : line + '\n') } catch { /* log is best effort */ }
}

async function waitForSidecar(url, timeoutMs = 45000) {
  const deadline = Date.now() + timeoutMs
  let last = ''
  while (Date.now() < deadline) {
    if (sidecar && sidecar.exitCode !== null) throw new Error('HydraRe 后端已退出：' + last)
    try {
      const response = await fetch(url + '/healthz')
      if (response.ok) {
        const body = await response.json()
        if (body && body.application === 'hydrare') return body
      }
      last = 'HTTP ' + response.status
    } catch (error) {
      last = error.message
    }
    await delay(250)
  }
  throw new Error('等待 HydraRe 后端就绪超时：' + last)
}

async function startSidecar() {
  const binary = sidecarPath()
  if (!fs.existsSync(binary)) {
    throw new Error('找不到 HydraRe 后端：' + binary + '\n请先在仓库根目录执行 go build -o bin/hydrare.exe ./cmd/hydrare。')
  }
  if (!fs.existsSync(path.join(webDir(), 'index.html'))) {
    throw new Error('找不到前端资源：' + path.join(webDir(), 'index.html') + '\n请先在 web 目录执行 npm run build。')
  }
  fs.mkdirSync(dataDir, { recursive: true })
  fs.mkdirSync(logsDir, { recursive: true })
  sidecarLog = fs.createWriteStream(path.join(logsDir, 'sidecar.log'), { flags: 'a' })
  writeLog('\n=== HydraRe desktop sidecar ' + new Date().toISOString() + ' ===')

  const port = await findFreePort()
  token = randomBytes(32).toString('hex')
  baseURL = 'http://127.0.0.1:' + port
  writeLog('sidecar listening: ' + baseURL)
  const args = [
    '-addr', '127.0.0.1:' + port,
    '-data-dir', dataDir,
    '-web-dir', webDir(),
    '-desktop-token', token,
    '-desktop',
  ]
  sidecar = spawn(binary, args, {
    cwd: appRoot(),
    windowsHide: true,
    stdio: ['ignore', 'pipe', 'pipe'],
    env: { ...process.env, HYDRARE_DESKTOP: '1', HYDRARE_HOST_TOOLS: '0', HYDRARE_DOCKER_TOOLBOX: '1', HYDRARE_TOOLBOX_COMPOSE: path.join(appRoot(), 'docker', 'toolbox', 'compose.yml') },
  })
  sidecar.stdout.on('data', (chunk) => writeLog(chunk.toString('utf8')))
  sidecar.stderr.on('data', (chunk) => writeLog(chunk.toString('utf8')))
  sidecar.on('error', (error) => writeLog('spawn failed: ' + error.message))
  sidecar.on('exit', (code, signal) => {
    writeLog('sidecar exited code=' + code + ' signal=' + signal)
    if (!quitting) {
      dialog.showErrorBox('HydraRe 后端已停止', '后端进程意外退出（' + (code ?? signal) + '）。\n日志：' + path.join(logsDir, 'sidecar.log'))
      app.quit()
    }
  })

  const health = await waitForSidecar(baseURL)
  const api = await fetch(baseURL + '/api/state', { headers: { 'X-HydraRe-Desktop-Token': token } })
  if (!api.ok) throw new Error('桌面令牌校验失败：HTTP ' + api.status)
  writeLog('sidecar ready: ' + JSON.stringify(health) + ' · api auth ok')
  return health
}

function stopSidecar() {
  const child = sidecar
  sidecar = null
  if (!child) return Promise.resolve()
  return new Promise((resolve) => {
    let finished = false
    const finish = () => {
      if (finished) return
      finished = true
      resolve()
    }
    child.once('exit', finish)
    try {
      if (process.platform === 'win32') {
        execFile('taskkill', ['/pid', String(child.pid), '/T', '/F'], () => {})
      } else {
        child.kill('SIGTERM')
      }
    } catch { /* already gone */ }
    setTimeout(() => {
      try { child.kill('SIGKILL') } catch { /* already gone */ }
      finish()
    }, 3000)
  })
}

function installSessionGuards() {
  const ses = session.defaultSession
  ses.webRequest.onBeforeSendHeaders(
    { urls: [baseURL + '/*'] },
    (details, callback) => {
      details.requestHeaders['X-HydraRe-Desktop-Token'] = token
      callback({ requestHeaders: details.requestHeaders })
    },
  )
  const allowed = new Set(['clipboard-read', 'clipboard-sanitized-write', 'notifications', 'fullscreen'])
  ses.setPermissionRequestHandler((_contents, permission, callback) => callback(allowed.has(permission)))
  ses.setPermissionCheckHandler((_contents, permission) => allowed.has(permission))
  ses.on('will-download', (_event, item) => {
    item.setSaveDialogOptions({ title: '保存 HydraRe 文件' })
  })
}

function createWindow() {
  mainWindow = new BrowserWindow({
    width: 1480,
    height: 940,
    minWidth: 1100,
    minHeight: 720,
    show: false,
    backgroundColor: '#f6f4ee',
    title: 'HydraRe',
    icon: fs.existsSync(iconPath()) ? iconPath() : undefined,
    webPreferences: {
      preload: path.join(__dirname, 'preload.js'),
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
      devTools: false,
      spellcheck: false,
      webSecurity: true,
    },
  })
  const reveal = () => { if (mainWindow && !mainWindow.isDestroyed() && !mainWindow.isVisible()) mainWindow.show() }
  mainWindow.once('ready-to-show', reveal)
  mainWindow.webContents.once('did-finish-load', () => {
    reveal()
    void mainWindow.webContents.executeJavaScript('fetch("/api/state", { cache: "no-store" }).then(r => r.status).catch(() => -1)')
      .then((status) => writeLog('renderer api status=' + status))
      .catch((error) => writeLog('renderer api check failed: ' + error.message))
  })
  setTimeout(reveal, 1500)
  mainWindow.on('closed', () => { mainWindow = null })
  mainWindow.webContents.setWindowOpenHandler(({ url }) => {
    if (/^https?:\/\//i.test(url)) void shell.openExternal(url)
    return { action: 'deny' }
  })
  mainWindow.webContents.on('will-navigate', (event, url) => {
    if (!url.startsWith(baseURL)) {
      event.preventDefault()
      if (/^https?:\/\//i.test(url)) void shell.openExternal(url)
    }
  })
  void mainWindow.loadURL(baseURL + '/')
}

const mirrorWindows = new Map()

function mirrorWindowSize(screenWidth, screenHeight) {
  const width = Number(screenWidth) || 0
  const height = Number(screenHeight) || 0
  if (width <= 0 || height <= 0) return { width: 480, height: 940 }
  const maxScreenHeight = 900
  const maxScreenWidth = 1000
  let screenH = maxScreenHeight
  let screenW = screenH * width / height
  if (screenW > maxScreenWidth) {
    screenW = maxScreenWidth
    screenH = screenW * height / width
  }
  return { width: Math.round(Math.max(360, screenW + 58)), height: Math.round(Math.max(560, screenH + 40)) }
}

function createMirrorWindow(serial = '', screenWidth = 0, screenHeight = 0) {
  const key = String(serial || 'default')
  const existing = mirrorWindows.get(key)
  if (existing && !existing.isDestroyed()) {
    if (existing.isMinimized()) existing.restore()
    existing.show()
    existing.focus()
    return
  }
  const size = mirrorWindowSize(screenWidth, screenHeight)
  const win = new BrowserWindow({
    width: size.width,
    height: size.height,
    useContentSize: true,
    minWidth: 360,
    minHeight: 560,
    title: serial ? 'HydraRe · 设备投屏 · ' + serial : 'HydraRe · 设备投屏',
    icon: fs.existsSync(iconPath()) ? iconPath() : undefined,
    backgroundColor: '#0f1110',
    autoHideMenuBar: true,
    webPreferences: {
      preload: path.join(__dirname, 'preload.js'),
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
      devTools: false,
      spellcheck: false,
      webSecurity: true,
    },
  })
  mirrorWindows.set(key, win)
  win.setMenu(Menu.buildFromTemplate([{
    label: '视图',
    submenu: [
      { label: '置顶', type: 'checkbox', checked: false, click: (item) => win.setAlwaysOnTop(item.checked, 'floating') },
      { role: 'reload', label: '重新加载' },
      { type: 'separator' },
      { role: 'close', label: '关闭投屏窗口' },
    ],
  }]))
  win.on('closed', () => { mirrorWindows.delete(key) })
  win.webContents.setWindowOpenHandler(({ url }) => {
    if (/^https?:\/\//i.test(url)) void shell.openExternal(url)
    return { action: 'deny' }
  })
  const query = '/?standalone=1' + (serial ? '&serial=' + encodeURIComponent(serial) : '') + '#mirror'
  writeLog('mirror window opened: ' + (serial || 'default'))
  void win.loadURL(baseURL + query)
  win.webContents.once('did-finish-load', () => writeLog('mirror window loaded: ' + win.webContents.getURL() + ' · windows=' + BrowserWindow.getAllWindows().length))
}

function buildMenu() {
  const template = [
    {
      label: '文件',
      submenu: [
        { label: '打开数据目录', click: () => void shell.openPath(dataDir) },
        { label: '打开日志目录', click: () => void shell.openPath(logsDir) },
        { type: 'separator' },
        { role: 'quit', label: '退出' },
      ],
    },
    {
      label: '视图',
      submenu: [
        { role: 'reload', label: '重新加载' },
        { role: 'forceReload', label: '强制重新加载' },
        { type: 'separator' },
        { role: 'resetZoom', label: '实际大小' },
        { role: 'zoomIn', label: '放大' },
        { role: 'zoomOut', label: '缩小' },
        { role: 'togglefullscreen', label: '全屏' },
      ],
    },
    {
      label: '窗口',
      submenu: [
        { label: '打开设备投屏窗口', click: () => createMirrorWindow() },
        { type: 'separator' },
        { role: 'minimize', label: '最小化' },
        { role: 'close', label: '关闭窗口' },
      ],
    },
    {
      label: '帮助',
      submenu: [
        {
          label: '关于 HydraRe',
          click: () => dialog.showMessageBox({
            type: 'info',
            title: '关于 HydraRe',
            message: 'HydraRe',
            detail: '本地移动应用安全审查工作台\nElectron + Go sidecar\n版本 ' + app.getVersion(),
          }),
        },
      ],
    },
  ]
  Menu.setApplicationMenu(Menu.buildFromTemplate(template))
}

function buildTray() {
  if (!fs.existsSync(iconPath())) return
  tray = new Tray(trayImage())
  tray.setToolTip('HydraRe')
  tray.setContextMenu(Menu.buildFromTemplate([
    { label: '显示 HydraRe', click: () => { if (mainWindow) { mainWindow.show(); mainWindow.focus() } } },
    { label: '打开数据目录', click: () => void shell.openPath(dataDir) },
    { type: 'separator' },
    { label: '退出', click: () => app.quit() },
  ]))
  tray.on('click', () => { if (mainWindow) { mainWindow.show(); mainWindow.focus() } })
}

async function bootstrap() {
  app.setAppUserModelId(APP_ID)
  dataDir = process.env.HYDRARE_DESKTOP_DATA_DIR || path.join(app.getPath('userData'), 'data')
  logsDir = path.join(app.getPath('userData'), 'logs')
  try {
    await startSidecar()
    installSessionGuards()
    buildMenu()
    createWindow()
    buildTray()
    if (process.argv.includes('--mirror-window')) createMirrorWindow()
    ipcMain.handle('desktop:info', () => ({
      version: app.getVersion(),
      platform: process.platform,
      packaged: app.isPackaged,
      dataDir,
      logsDir,
    }))
    ipcMain.handle('desktop:open-data', () => shell.openPath(dataDir))
    ipcMain.handle('desktop:open-logs', () => shell.openPath(logsDir))
    ipcMain.handle('desktop:open-mirror', (_event, serial, width, height) => { createMirrorWindow(String(serial || ''), Number(width) || 0, Number(height) || 0) })
  } catch (error) {
    dialog.showErrorBox('HydraRe 启动失败', error.message + '\n\n日志：' + path.join(logsDir, 'sidecar.log'))
    await stopSidecar()
    app.quit()
  }
}

const gotLock = app.requestSingleInstanceLock()
if (!gotLock) {
  app.quit()
} else {
  app.on('second-instance', () => {
    if (mainWindow) {
      if (mainWindow.isMinimized()) mainWindow.restore()
      mainWindow.show()
      mainWindow.focus()
    }
  })
  app.whenReady().then(bootstrap)
  app.on('activate', () => { if (!mainWindow && baseURL) createWindow() })
  app.on('window-all-closed', () => {
    if (process.platform !== 'darwin') app.quit()
  })
  app.on('before-quit', (event) => {
    if (quitting) return
    quitting = true
    event.preventDefault()
    void stopSidecar().finally(() => app.exit(0))
  })
}
