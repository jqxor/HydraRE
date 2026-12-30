<p align="center">
  <img src="web/public/brand/hydrare-mark.png" width="88" alt="HydraRe">
</p>

<h1 align="center">HydraRe</h1>

<p align="center">
  A local multi-platform security review and CTF workbench<br>
  Android · Windows · Linux · CTF · Electron desktop
</p>

<p align="center">
  <a href="LICENSE"><img alt="License: AGPL-3.0" src="https://img.shields.io/badge/license-AGPL--3.0-2ea44f"></a>
  <img alt="Go 1.25+" src="https://img.shields.io/badge/Go-1.25%2B-00ADD8?logo=go&logoColor=white">
  <img alt="Node.js 22.13+" src="https://img.shields.io/badge/Node.js-22.13%2B-339933?logo=nodedotjs&logoColor=white">
  <img alt="Windows / macOS / Linux" src="https://img.shields.io/badge/platform-Windows%20%7C%20macOS%20%7C%20Linux-555">
  <a href="https://github.com/jqxor/HydraRE/releases"><img alt="Release" src="https://img.shields.io/github/v/release/jqxor/HydraRE?include_prereleases&sort=semver"></a>
</p>

<p align="center">
  <a href="#what-is-hydrare">Overview</a> ·
  <a href="#platforms">Platforms</a> ·
  <a href="#ctf-workbench">CTF</a> ·
  <a href="#quick-start">Quick Start</a> ·
  <a href="#architecture">Architecture</a> ·
  <a href="#security-and-data">Security</a> ·
  <a href="README.md">中文</a>
</p>

---

## What is HydraRe

HydraRe is a fully local security review and challenge-solving workbench. It keeps material selection, platform and direction choice, Agent planning, evidence capture, and report delivery in one task model while keeping Android, Windows, Linux, and CTF workflows separate.

Core pieces:

- **Electron desktop shell + Go sidecar**: the shell owns the window and local assets; the Go process owns tasks, Agents, devices, traffic, SQLite, and reports.
- **React workbench**: overview, tasks, unified queue, sample library, traffic, assets, intelligence, knowledge, device wall, settings, and audit pages.
- **Agent runtime**: task execution uses the Oh My Pi (`omp`) RPC kernel; HydraRe owns queueing, Provider injection, guard approvals, evidence, subagent events, and reports, with lazy Skills/MCP loading, an auto-injected runtime-environment Skill, context compaction, and resume.
- **Docker toolbox**: jadx, radare2, Frida, nmap, nuclei, YARA, SQLMap, REA, web/network utilities, and a complete CTF toolchain.
- **Evidence-backed delivery**: vulnerability tasks produce formal vulnerability reports (Markdown + Word); CTF tasks produce a professional CTF Writeup with challenge metadata, TL;DR, key solution, exploit steps, script index, flag verification, and evidence index.

## Platforms

| Platform | Runtime | Notes |
| --- | --- | --- |
| **Android** | Bound ADB device / emulator; static tools in Docker toolbox | APK samples, server / client / both directions, hooks, HTTPS capture, UI observation, device wall |
| **Windows** | Windows host PowerShell; static tools in Docker toolbox | Client-side local trust-boundary analysis; no Android device required |
| **Linux** | Docker toolbox first, WSL fallback; static tools in Docker toolbox | Client-side ELF / service analysis; no Android device required |
| **CTF** | Docker toolbox (falls back to WSL / host) | Independent from vulnerability review; multi-direction solving; goal is a verified flag |

Vulnerability review tasks support:

- Multi-select directions: server, client, or both.
- Sample library with file / folder / drag-and-drop upload; no file-type restriction.
- Unified queue with whole-task drag reordering, parallel/sequential plans, pause, resume, and cancel.
- An automatic dedicated dynamic-validation stage after main modules; CTF tasks skip it.
- Editable goal split into **Purpose** and **Shared acceptance** for non-CTF tasks; CTF tasks use the default flag goal automatically.
- Host fact-based final reports; interrupted / blocked / cancelled tasks keep completed evidence and workspace files.
- **Automatic retry and offline-first execution**: when the model service, an upstream API, or a remote target is temporarily unreachable, the task stays queued and retries with bounded exponential backoff instead of auto-pausing or becoming `blocked`; only the user can pause or cancel. When a remote target is down, the Agent first finishes offline reverse engineering, static analysis, and local reproduction, and asks the user for a target address or account login only after local work is complete.

## CTF Workbench

CTF is a dedicated platform and module that does not reuse Android / Windows / Linux vulnerability acceptance.

### Creating a CTF task

- Select platform **CTF**.
- Multi-select directions: **Web / Reverse / Pwn / Misc / Crypto**.
- Fill target address (`host:port` or URL) and challenge description (paste statement, hints, flag format, attachment notes).
- Pick test samples: optional for **Web**, attachments for other directions, or sample-only for offline challenges.
- Default goal: obtain the flag and deliver reproducible steps and evidence.

### Capabilities

- Default Agents: root Agent `ctf-lead` (Planner) and direction Workers `ctf-web`, `ctf-reverse`, `ctf-pwn`, `ctf-misc`, `ctf-crypto`.
- Default Skills: the matching OpenCode CTF skill packages — `ctf-solver` (overall workflow), `ctf-web` / `ctf-reverse` / `ctf-pwn` / `ctf-misc` / `ctf-crypto` (direction skills), plus `ctf-anti-honeypot` for anti-honeypot and decoy-flag awareness; Planner / Worker parallel dispatch, `agent_spawn_batch`, `agent_wait_any`, and per-intent output directories.
- Toolbox includes `ctf-mcp` (codec / hash / flag scan / HTTP helper) and CTF tooling:
  `pwntools`, `pycryptodome`, `gmpy2`, `z3-solver`, `requests`, `unicorn`, `tshark`, `binwalk`, `foremost`, `steghide`, `exiftool`, `zbarimg`, `socat`, `netcat`, `radare2`, `gdb`, `qemu-user`, `sqlmap`, `nuclei`, `ffuf`, `nmap`.
- No vulnerability traffic proxy, no Android device, no E1–E4 gates, no vulnerability report requirement; flags must come from real responses, program output, or decrypted data. Any flag-shaped candidate (real or decoy) is immediately recorded as task output with candidate evidence and `handoff/ctf/flag.json`, and the frontend shows a small popup; analysis continues until verification succeeds or the user pauses, without blocking in repeated verification loops. When the remote target is unreachable, finish local reverse engineering, static analysis, payload/script construction, and local reproduction first, retry the remote with backoff, and ask the user for target or login details only after local work is complete.
- Finished CTF tasks generate a **CTF Writeup** (Markdown + Word) under `result/` using a professional CTF writeup template: challenge metadata, TL;DR, challenge material and first-look analysis, key solution, exploit/solving steps, script and command index, flag and verification, dead ends / blockers, and evidence index. Intermediate runs use a CTF progress report with the same structure instead of the vulnerability report template. If only a candidate is retained or no flag is obtained, verification status and blockers are recorded honestly.

## Workbench Modules

| Module | Capabilities |
| --- | --- |
| **Overview / Outcomes** | Project and task overview, recent tasks, outcome summaries and filters; CTF flag display |
| **Tasks** | Create, filter, start, pause, resume, cancel, delete; execution path, capability trail, evidence, findings/clues, report, side questions |
| **Queue** | Running / waiting / available groups; whole-task drag ordering and plans; cancellation without side effects |
| **Samples** | Any-file upload, SHA-256, source/version metadata; staged into task workspace |
| **Traffic & Assets** | HTTP / HTTPS plaintext capture, flow index/detail/PCAP, replay, endpoint catalog |
| **Devices** | ADB device / emulator registration, screen wall, independent mirror windows, UI observation and actions, environment/CA preparation |
| **Intelligence / Knowledge** | Task/project intelligence, encrypted sensitive storage, global knowledge base; user-initiated capture after completion |
| **Settings** | Providers/models, Agents / Skills / MCP, Docker toolbox, work directory, appearance |
| **Audit / Guard** | Operation logs, guard approvals, command/HTTP policy, audit export, guard reviews |

### Agent Orchestration

- Root Agent acts as Planner; child Agents act as Workers executing one intent and returning facts, evidence, and blockers.
- Capability catalog is frozen into each task snapshot; main and child Agents can use all enabled Skills, MCP servers, and roles as needed.
- A `运行环境` (runtime environment) Skill is generated and injected at startup with OS, shell backend, workspace, temporary directory, and probed tool versions/paths; version probes are cached in-process for 10 minutes so modules and tasks do not repeatedly explore the environment.
- Skills are not scanned eagerly: omp starts with `--no-skills` and loads individual skills on demand through `hydrare_intel skill_load` or by reading `.agents/skills/<id>/SKILL.md`.
- External MCP servers are lazy-loaded: `.omp/mcp.json` only exposes the built-in `hydrare_intel` server; Docker / CTF / security-tool MCP servers start on first use through `mcp_list` / `mcp_tools` / `mcp_call` and reuse their connection.
- Automatic context compaction, checkpoints, resume, interrupted-subagent protection, automatic retry with backoff for runtime/acceptance blockers, and JSON contract correction; unattended runs never pause themselves.
- Supports OpenAI Responses, Chat Completions, and Anthropic Messages; Provider credentials are encrypted at rest.
- Supports importing local OpenDesign runtime settings, plus custom Providers / Agents / Skills / MCP.

## Quick Start

### 1. Electron Desktop App

Task execution requires the Oh My Pi (`omp`) executable. On Windows run `irm https://omp.sh/install.ps1 | iex`, or set `HYDRARE_OMP_BIN` to `omp.exe`; HydraRe also searches `PATH` and `%LOCALAPPDATA%\omp\omp.exe`. For each task HydraRe generates an isolated omp configuration and injects the selected Provider, model, MCP servers, and guard extension into the omp RPC session.

Windows artifacts under `desktop/dist/`:

| File | Purpose |
| --- | --- |
| `desktop/dist/win-unpacked/HydraRe.exe` | Run without installing |
| `desktop/dist/HydraRe-Setup-<version>.exe` | NSIS installer |
| `desktop/dist/HydraRe-Portable-<version>.exe` | Portable executable |

When Electron starts it:

- picks a free loopback port and starts the Go sidecar;
- injects a random `X-HydraRe-Desktop-Token` so only the Electron renderer can access `/api`;
- loads `web/dist` and the Go sidecar from resources;
- uses `%APPDATA%\HydraRe\data` as the default data directory (override with `HYDRARE_DESKTOP_DATA_DIR`);
- writes logs to `%APPDATA%\HydraRe\logs\sidecar.log`.

The sidecar stops when the window closes / app exits.

### 2. Build Electron From Source

Requirements: Go 1.25+, Node.js 22.13+, MinGW-w64 GCC (Windows) or GCC / Clang (macOS / Linux), Python 3.

```powershell
npm --prefix web ci
npm --prefix web run build

# Build Go sidecar (bin\hydrare.exe)
go build -trimpath -o bin/hydrare.exe ./cmd/hydrare

# Install desktop dependencies and start dev Electron
cd desktop
npm ci
npm start
```

Package Electron:

```powershell
cd desktop
npm run pack    # produces dist\win-unpacked\HydraRe.exe
npm run dist    # also produces NSIS installer and portable exe
```

`npm run dist` rebuilds the sidecar first, then packages `bin/hydrare.exe`, `web/dist`, and `docker/toolbox` into desktop resources.

### 3. Local Development / Source Startup

```sh
npm --prefix web ci
npm --prefix web run build

# Build and start local Go backend (default http://127.0.0.1:39190)
python3 scripts/build.py
./bin/hydrare
```

Windows PowerShell:

```powershell
npm --prefix web ci
python scripts/build.py
.\bin\hydrare.exe
```

Repository launchers `start.bat` (Windows) and `start.command` (macOS / Linux) check dependencies, build when stale, and start the local sidecar. Source mode uses `work/` under the repository as its default data directory.

Development commands:

```sh
make dev        # Go backend
make web        # Vite dev server
make test-go    # go test -race ./...
make test-web   # frontend tests + build
make test       # Go tests + frontend tests + build + smoke
make package    # release package for current host
```

### 4. First-Time Configuration

1. **Create a project** with a scope (URL / domain / IP; empty scope means no extra filtering, not authorization for out-of-scope targets).
2. **Configure a model Provider** in Settings; task execution needs a model, while samples and device management work independently.
3. **Prepare the tool environment**: start Docker Desktop and build `hydrare-toolbox:local` on first use.
4. **Select platform and create a task**: Android binds a device; Windows / Linux choose direction and entry; CTF chooses directions and target/description/attachments.
5. **Start and monitor**: start from Tasks or Queue; pause/resume/cancel preserve completed evidence and workspace files.

## Docker Toolbox

`docker/toolbox/` runs tools in a read-only root filesystem container with `cap_drop: ALL` and `no-new-privileges`. Tools never touch host PATH, and the Docker socket is not mounted by default.

```powershell
docker compose -f docker/toolbox/compose.yml build
docker compose -f docker/toolbox/compose.yml run --rm toolbox "jadx --version"
```

For restricted networks, set mirror arguments (see `docker/toolbox/README.md`):

```powershell
$env:APT_MIRROR = 'mirrors.aliyun.com'
$env:GITHUB_MIRROR = 'https://ghfast.top/https://github.com'
$env:NODE_MIRROR = 'https://npmmirror.com/mirrors/node'
$env:PIP_INDEX_URL = 'https://mirrors.aliyun.com/pypi/simple'
docker compose -f docker/toolbox/compose.yml build
```

Current toolbox contents:

- Reverse / client: `jadx`, `apktool`, `radare2`, `binwalk`, `frida`, `REA` (with `reverse-engineer-anything` skill), `jadx-mcp`, `rea-mcp`;
- Web / network: `curl`, `wget`, `ffuf`, `nuclei`, `sqlmap`, `nmap`, `pentest-mcp`;
- Scripting / build: `python3`, `node` 24, `gcc`, `clang`, `gdb`, `qemu-user`, `default-jdk-headless`;
- Files / forensics: `file`, `readelf`, `objdump`, `strings`, `YARA`, `LIEF`, `pefile`, `capstone`, `foremost`, `exiftool`, `steghide`, `zbarimg`, `tshark`;
- CTF: `pwntools`, `pycryptodome`, `gmpy2`, `z3-solver`, `requests`, `unicorn`, `socat`, `netcat`, `ctf-mcp`;
- Other: `rust_ASC` MCP, Android platform-tools / build-tools (`adb`, `aapt`, `aapt2`, `apksigner`, `dexdump`, `apkanalyzer`), `git`, `jq`, `ripgrep`.

The desktop app sets `HYDRARE_DOCKER_TOOLBOX=1` and injects toolbox MCP servers; CTF tasks automatically receive them when the image is available. USB / ADB is not exposed to the container by default; configure `ADB_SERVER_SOCKET` explicitly per `docker/toolbox/README.md` if required.

## Architecture

<p align="center">
  <img src="assets/architecture-flow.png" alt="HydraRe architecture flow" width="100%">
</p>

<p align="center"><sub>Diagram source: <a href="assets/architecture-flow.svg">assets/architecture-flow.svg</a></sub></p>

| Directory | Responsibility |
| --- | --- |
| `cmd/hydrare/` | Go sidecar entry; `report`, `import-legacy`, `mcp-intel`, `mcp-exec` subcommands |
| `internal/ompagent/` | Oh My Pi (`omp`) RPC kernel adapter: session config, event/callback mapping, guard extension, MCP injection |
| `internal/agent/` | Legacy Agent contracts, types, and historical session compatibility (production tasks run on omp) |
| `internal/platform/` | Platforms, tasks, queue, evidence, guard, capability catalog, reports, devices, traffic, intelligence, knowledge, CTF |
| `internal/modelapi/` | OpenAI Responses / Chat Completions / Anthropic Messages adapters |
| `internal/guard/` | Command and HTTP guard policies, policy snapshots, audit |
| `internal/traffic/` | Local capture proxy: HTTP/1.1 plaintext, TLS, WebSocket handshake records |
| `internal/device/` | ADB, emulator, VPN/CA, Frida, UI automation |
| `internal/reportdoc/` | Markdown / Word (DOCX) report rendering |
| `internal/platform/defaults/` | Built-in Skills, Agents, manifest (currently v40) |
| `docker/toolbox/` | Security tools and MCP container |
| `assets/` | Architecture diagram and documentation assets |
| `web/` | React + TypeScript workbench |
| `desktop/` | Electron shell and packaging (`main.js`, `preload.js`, `scripts/`, `assets/`) |
| `android-capture/` | Android device helper (Java, AGPL-3.0) |
| `scripts/` | Build, launch, smoke, and helper scripts |

## Security and Data

- **Loopback only**: the sidecar binds `127.0.0.1` / `::1` and validates `Host`, `Origin`, `Sec-Fetch-Site`; Electron mode adds a random desktop token for `/api`.
- **Encrypted secrets**: model keys, accounts, and tokens are stored with AES-GCM using `secret.key` in the data directory. Back up `secret.key` with your data; without it historical credentials cannot be decrypted.
- **Tool isolation**: Docker toolbox uses read-only root filesystem, `cap_drop ALL`, `no-new-privileges`, and no Docker socket mount by default.
- **Audit trail**: API operations, guard decisions, Agent tool calls, and model usage are recorded.
- **No telemetry**: only configured model providers, download sources, app stores, and test targets generate network traffic. With external models, task context is sent to the configured provider.
- **Data retention**: completed, failed, or cancelled tasks keep their workspace files. `work/` and desktop data directories may contain cookies, tokens, accounts, flags, reports, and business data; restrict access and set your own retention policy.
- **CTF scope**: send only challenge-solving traffic to authorized targets; do not attack out-of-scope hosts, persist on target systems, or affect other players.

### Data Layout

Desktop default:

```text
C:\Users\<user>\AppData\Roaming\HydraRe\data\
  hydrare.sqlite           main database
  agent.sqlite             Agent database
  secret.key               credential encryption key
  workspaces\<project>\<task>\  project / task workspaces
  samples\<sample-id>.blob     global sample store
  resources\               resource captures
  appstore-downloads\      app store downloads
```

Source / local web mode uses `work/` under the repository with the same layout. The work directory can be changed in Settings; existing projects and samples keep their original paths and are not migrated automatically.

## Compliance

HydraRe is intended only for **authorized security review of your own systems, authorized commissioned testing, CTF challenge solving, and lawful training/demos**. Obtain authorization before testing and remain responsible for scope, data handling, flag submission, and report disclosure. Do not use it for unauthorized attacks, privacy violations, or system damage. The notes below are not legal advice.

- **Authorization**: define targets, accounts, allowed actions, and time windows in project / engagement records; third-party APIs and external models require separate authorization and data-processing checks.
- **Evidence handling**: prefer test accounts, synthetic data, and minimal necessary non-sensitive evidence; restrict access, export, and retention of sensitive material.
- **External models**: confirm recipient, processing location, and necessary fields before sending task context; comply with applicable personal-information and cross-border requirements.
- **Disclosure**: report vulnerabilities through the vendor's security channel with affected versions, evidence, and remediation advice; follow applicable vulnerability-disclosure rules.

The project is provided "as is" without warranties; authors are not responsible for unauthorized or out-of-scope use.

## Development and Testing

```sh
gofmt -w cmd internal
go vet ./...
go test ./internal/platform
npm --prefix web test
npm --prefix web run build
```

- Backend tests cover platform constraints, CTF task lifecycle/reporting, queue scheduling, default resources, runtime, and report generation.
- Frontend tests cover task creation (including CTF directions, description, optional samples), task detail, reports, outcomes, queue, and settings.
- Read [CONTRIBUTING.md](CONTRIBUTING.md) before submitting. Report security issues privately per [SECURITY.md](SECURITY.md); do not open public issues for unfixed vulnerabilities.

### FAQ

**Electron app fails to start**  
Run `desktop/dist/win-unpacked/HydraRe.exe` (or rebuild with `cd desktop && npm run dist`); do not double-click `bin/hydrare.exe` — that is only the Go sidecar. Desktop logs: `%APPDATA%\HydraRe\logs\sidecar.log`.

**Local backend port 39190 is occupied**  
Use another address: `./bin/hydrare -addr 127.0.0.1:39195` (Windows: `.\bin\hydrare.exe -addr 127.0.0.1:39195`). Electron chooses a free port automatically.

**Docker toolbox unavailable or slow to build**  
Start Docker Desktop and run `docker compose -f docker/toolbox/compose.yml build`. On restricted networks set `APT_MIRROR`, `GITHUB_MIRROR`, `NODE_MIRROR`, `PIP_INDEX_URL` as shown above. If the image is unavailable, tool calls fail explicitly and never fall back to host tools.

**Old projects missing after changing work directory**  
HydraRe does not migrate existing projects or samples. Back up the old directory, keep or move old workspaces/samples manually, then change the work directory in Settings.

**Is data preserved after upgrades?**  
Yes. Source mode defaults to `work/`, desktop defaults to `%APPDATA%\HydraRe\data`; rebuilding binaries or packaging does not delete data. Back up the data directory and `secret.key` before upgrading.

**Windows cannot find gcc**  
Install MSYS2 and run `pacman -S --needed base-devel mingw-w64-x86_64-gcc`, then add `C:\msys64\mingw64\bin` to `PATH`. The launch script also tries this location automatically.

## License and Credits

Released under **GNU Affero General Public License v3.0 (AGPL-3.0-only)**; see [LICENSE](LICENSE).

HydraRe is a derivative of [Baiz](https://github.com/Seren0721/Biaz) (Copyright (C) 2026 Baiz contributors); original copyright and license notices are retained under AGPL-3.0; see [NOTICE](NOTICE).

`android-capture/` is derived from [HTTP Toolkit for Android](https://github.com/httptoolkit/httptoolkit-android), also published under AGPL-3.0; see [android-capture/THIRD_PARTY.md](android-capture/THIRD_PARTY.md) and [android-capture/LICENSE](android-capture/LICENSE).

UI fonts IBM Plex Sans / IBM Plex Mono use the SIL Open Font License 1.1. Built-in CTF Skills retain their upstream OpenCode / ClawHub MIT / MIT-0 terms (`ctf-anti-honeypot` is original to this project, MIT). Other dependencies retain their respective licenses; see [NOTICE](NOTICE) for details.

---

HydraRe is for **authorized** security review and CTF solving. Get authorization before testing.
