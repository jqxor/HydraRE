# HydraRe 多文件二进制分析设计

## 1. 目标

把 HydraRe 从“Android 应用审查工作台”扩展为通用二进制与移动应用材料分析平台，支持一次上传和分析多份相关文件：

- Windows PE：`.exe`、`.dll`、`.sys`、`.msi`
- Linux / Android ELF：`.elf`、`.so`、无扩展名二进制
- Android：`.apk`、`.aab`、`.dex`、`.jar`
- Apple：Mach-O、`.dylib`（后期）
- 压缩/镜像：`.zip`、`.tar.gz`、`.7z`、固件包
- 其他：脚本、配置、证书、PDB、符号表

一个任务可以包含一个“材料包”（Bundle），材料包内允许多个文件、目录和嵌套归档。分析结果按文件组织，同时保留跨文件关系。

## 1.1 项目自动分类与设备解耦

当前项目/任务链路默认认为输入是 Android APK，`Project` 和原生任务都要求设备。多文件分析需要改成：

```text
Project.kind: android | binary | mixed | auto
Task.analysis_kind: static | dynamic | android
```

规则：

- 项目不再强制绑定设备；设备只在 `dynamic` / `android` 任务中必填
- 首次上传文件后自动识别类型：
  - 全部 APK/AAB → `android`
  - PE/ELF/Mach-O/文档/压缩包 → `binary`
  - 混合 → `mixed`
- 创建项目时可选择「自动识别」，也可以先上传文件再回填类型
- 任务创建页按 `analysis_kind` 显示/隐藏设备选择：
  - `static`：不显示设备，只选分析 profile
  - `dynamic`：显示设备
  - `android`：显示设备与安装/登录选项
- 旧项目/旧任务保持 `android + dynamic` 语义，不迁移设备绑定

这意味着不能只改前端校验；`POST /api/projects`、`CreateTaskWithOptions`、`Task` 状态机和 runtime 都需要允许“无设备静态任务”。

## 2. 核心模型

```text
SampleBundle
  id, project_id, task_id, name, source, created_at
  total_files, total_size, formats[], status

Artifact
  id, bundle_id, parent_id, relative_path
  name, size, sha256, md5, mime, format
  arch (x86, x64, arm, arm64, any)
  bits, endian, entrypoint, build_id, subsystem
  signed, packer, compiler, language
  created_at

AnalysisRun
  id, bundle_id, profile (quick|deep|dynamic)
  status, started_at, finished_at, error
  analyzer_versions{}, container_image

ArtifactResult
  run_id, artifact_id, analyzer, status
  summary_json, evidence_ref, output_files[]

Finding
  bundle_id, artifact_id, category, severity
  title, description, evidence_refs[], confidence
```

### 关键原则

- `SampleBundle` 是任务输入，`Artifact` 是文件，`AnalysisRun` 是可重复的分析批次。
- 原始文件只读保存；分析产物写独立目录。
- 同一 SHA-256 文件可复用，不重复上传；不同文件名保留为 Artifact alias。
- Android 现有 `Sample` 保持兼容，新增 Bundle 不破坏旧任务。

## 3. 上传与识别

```text
POST /api/sample-bundles          multipart, 多文件/目录/zip
GET  /api/sample-bundles/{id}
GET  /api/sample-bundles/{id}/artifacts
POST /api/sample-bundles/{id}/analyze
GET  /api/sample-bundles/{id}/analyses
GET  /api/sample-bundles/{id}/findings
```

识别顺序：

1. 魔数与文件头：PE、ELF、Mach-O、ZIP/APK、DEX、PDF、脚本
2. 容器展开：APK/AAB/JAR/ZIP/7z/tar；保留相对路径和父文件关系
3. 架构解析：PE machine、ELF e_machine、Mach-O cputype
4. 签名与打包：Authenticode、APK 签名、UPX、常见 packer、Go/Rust 特征
5. 失败时退回 `file` + 熵 + strings，不阻断其他文件

## 4. 分析流水线

```text
ingest
  → identify
  → extract / unpack
  → per-file static
  → cross-file relations
  → optional dynamic
  → findings
  → report
```

### Quick（默认，安全）

全部在 Docker 内执行，不运行样本：

- SHA-256 / MD5 / size / MIME / format / arch
- `file`、`strings`（有界）、熵、节区、导入导出、符号
- PE：头、节区、资源、导入表、延迟导入、签名、.NET 元数据
- ELF：程序头、节区、动态依赖、RPATH、BuildID、符号
- APK：Manifest、权限、组件、签名、DEX 摘要、native 库清单
- YARA 规则匹配
- `capa` 能力识别（PE/ELF）
- `FLOSS` 字符串解码（可选）
- 结果写入 `ArtifactResult`

### Deep

按需启用：

- Ghidra headless / IDA headless（容器内）
- radare2 反汇编、函数、xref、调用图
- 反编译产物、伪代码、字符串交叉引用
- APK：jadx / apktool / dexdump
- 深度 YARA / capa / 相似样本
- 结果以文件形式落盘，前端按需读取

### Dynamic（显式授权）

默认关闭，逐任务开启：

- PE：Wine / QEMU 用户态（容器内）
- ELF：QEMU user / system
- APK：Android 模拟器或真机
- 网络默认禁用；需要抓包时单独挂载网络
- 所有执行在一次性容器内，任务结束销毁

## 5. 跨文件关系

多文件分析的核心不是“批量跑工具”，而是关系：

- APK → `lib/arm64-v8a/*.so`：native ELF 归属 APK
- ZIP/安装包 → 子文件：父子关系
- PE 资源 → 释放文件：dropper 关系
- 同名/相似哈希 → 版本关系
- 导入表 → 依赖 DLL/SO → 缺失依赖
- 字符串/URL/域名 → 全局 IOC 聚合
- 签名证书 → 同签名文件聚类
- 版本对比 → 函数/节区/导入差异

关系表：

```text
artifact_edges
  from_artifact_id, to_artifact_id
  kind (contains|drops|imports|signed_by|similar|version_of)
  evidence
```

## 6. Docker 执行

所有分析器在 `hydrare-toolbox` 内运行：

```text
/samples      只读挂载
/analysis     输出目录
/tool-cache   工具缓存 volume
```

隔离：

```text
read_only root
cap_drop ALL
no-new-privileges
network none（静态分析）
pids/memory/CPU 限制
一次性容器
```

工具来源：

- 复用 rekiller 镜像中的 jadx、Frida、nmap、nuclei、ffuf
- 新增 PE/ELF 分析工具：`file`、`readelf`、`objdump`、`binutils`、`yara`、`capa`、`floss`、`lief`、`pefile`、`capstone`；当前可用的已加入 toolbox，radare2 在 Debian bookworm 源中不可用，后续从源码构建
- 新增反编译：Ghidra headless、IDA headless（按授权）
- 动态：qemu-user、qemu-system、wine（仅显式启用）

Agent 不直接调用宿主二进制；分析任务只调用容器内命令。

## 7. UI

样本库从“单文件列表”改为两层：

```text
材料包
  ├─ 文件
  ├─ 交叉关系
  ├─ Findings
  └─ 报告
```

上传：

- 多选文件
- 拖入文件夹
- 上传 zip/tar，自动展开
- 显示识别出的格式、架构、大小、哈希
- 可选择“作为一个材料包”或“每个文件独立材料包”

材料包详情：

- 概览：文件数、格式分布、架构分布、签名/打包状态
- 文件树：按父文件/目录展开
- 文件页：基本信息、熵、节区、导入导出、字符串、YARA、capa
- 分析页：运行 quick/deep/dynamic，查看进度和日志
- 关系图：父子、导入、签名、相似
- Findings：按文件与类别筛选

## 8. 与任务/Agent 集成

Task 增加：

```text
artifact_bundle_id
analysis_profile
dynamic_allowed
```

Agent 工具：

```text
bundle_list
bundle_select
artifact_read
artifact_strings
artifact_sections
analysis_run
analysis_result
finding_add
```

Agent 只能读取分析结果和受控文件，不直接执行宿主命令。shell 工具继续走 Docker wrapper。

## 9. 实施顺序

### Phase 1：多文件材料包与 Quick 分析

- Bundle/Artifact 数据模型
- 多文件上传、zip 展开、格式识别
- 文件树 UI
- Quick 分析：hash、file、strings、熵、节区、导入、YARA

### Phase 2：PE/ELF/APK 适配器

- PE 解析与 Authenticode
- ELF 解析与依赖
- APK Manifest/签名/native 库
- 跨文件关系
- Docker 分析 worker 与结果缓存

### Phase 3：Deep 分析

- Ghidra/IDA headless
- radare2
- jadx/apktool
- 伪代码与函数/调用图
- 版本 diff

### Phase 4：动态分析

- QEMU/Wine/模拟器
- 网络隔离与抓包
- 行为时间线

## 10. 风险

- **样本执行风险**：默认不执行；动态分析必须显式开启，容器无网络、无宿主挂载。
- **容器逃逸**：只挂载只读输入和输出目录，`cap_drop`、`no-new-privileges`、只读 root。
- **大文件/压缩炸弹**：解压深度、总大小、单文件大小、文件数上限；超限标记不展开。
- **工具输出不可信**：所有输出做长度限制、HTML 转义、路径校验。
- **IDA/Ghidra 授权**：镜像只包含合法授权版本；不把许可证写进仓库。
- **性能**：Deep 分析按需运行，结果缓存；容器常驻 vs 一次性按任务选择。
