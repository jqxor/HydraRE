# HydraRe Desktop（Electron + Go sidecar）

Electron 只做窗口、托盘、下载、单实例和进程生命周期；工作台本体仍然是原来的 Go 后端和 React UI，因此功能与浏览器版一致。

## 开发运行

```sh
# 1. 构建前端
cd web && npm run build && cd ..

# 2. 构建 Go sidecar
go build -trimpath -o bin/hydrare.exe ./cmd/hydrare

# 3. 安装 Electron 依赖（首次）
cd desktop && npm install

# 4. 启动桌面壳
npm start
```

桌面壳会：

- 选择一个随机 loopback 端口，启动 `bin/hydrare.exe`；
- 传入一次性 `X-HydraRe-Desktop-Token`，只有壳注入的请求能调用 `/api`；
- 加载 `web/dist` 的 SPA；
- 数据目录默认 `%APPDATA%\HydraRe\data`，可用 `HYDRARE_DESKTOP_DATA_DIR` 覆盖；
- 日志在 `%APPDATA%\HydraRe\logs\sidecar.log`；
- 关闭窗口/退出时结束整个 sidecar 进程树。

开发者工具默认只在开发模式打开；打包后可用 `HYDRARE_DESKTOP_DEV=1` 或 `--dev` 临时打开。

## 打包

```sh
cd desktop
npm run dist
```

产物在 `desktop/dist/`：

- `HydraRe-Setup-0.1.0.exe`（NSIS 安装包）
- `HydraRe-Portable-0.1.0.exe`（便携版）

`electron-builder` 会把 `bin/hydrare.exe` 和 `web/dist` 放到 `resources/`；Go 后端通过 `-data-dir`、`-web-dir` 接收绝对路径，不依赖当前工作目录。

## 数据与兼容

- 浏览器版的数据目录是仓库下的 `work/`；桌面版默认使用用户数据目录，避免安装目录只读和升级覆盖。
- 如需沿用现有数据，启动前设置：
  ```powershell
  $env:HYDRARE_DESKTOP_DATA_DIR='E:\code\HydraRe\work'
  npm start
  ```
- 桌面模式会传 `-desktop`，禁用 Go 的浏览器自动更新；后续更新由 Electron 壳统一负责。

## 安全边界

- `contextIsolation: true`、`nodeIntegration: false`、`sandbox: true`；
- 后端仅监听 `127.0.0.1`；
- 所有 `/api/*` 必须带桌面令牌；静态资源仍由 loopback 提供；
- 外部链接交给系统浏览器，不在应用内导航；
- 只允许剪贴板、通知、全屏权限。

## 已知待补

- 自动更新（electron-updater + GitHub Release 签名）。
- 安装包代码签名 / SmartScreen 信誉。
- 托盘关闭行为目前是“关闭即退出”，如需要可改为最小化到托盘。
- macOS/Linux 的 sidecar 文件名与图标需要按平台调整；当前目标是 Windows exe。
