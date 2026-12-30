# AideWell Windows x64 preview guide / Windows 试用指南

This guide describes a portable preview candidate, not a signed installer or a
claim of native Windows test completion. Check the build notes and published
SHA256 before using a particular candidate. The application is derived from
Kandev. The user-facing product is AideWell; some legacy command and protocol names remain for compatibility.

## 1. 启动与配置

1. 解压 Windows x64 ZIP 到自己有写权限的普通本地目录（例如
   `D:\Apps\AideWell`）。不要直接从压缩包里运行。先在 PowerShell 中执行
   `Get-FileHash -Algorithm SHA256 .\AideWell-windows-x64.zip`，与发布的完整
   SHA256 比对（命令中的文件名按实际 ZIP 修改）。
2. 双击 `Start-AideWell.cmd`，或者在终端中切换到解压目录后执行：

   ```powershell
   .\Start-AideWell.cmd --headless --port 3000
   ```

   默认只在本机回环地址监听。以启动终端打印的 URL 为准；使用
   `--headless` 时手动在浏览器打开。保留启动进程，退出时使用 Ctrl+C。
   如端口冲突，换一个空闲端口即可。不要为了启动而关闭系统安全功能或以
   管理员身份运行。
3. 在 **Settings > Agents** 中选择一个已安装、可登录且支持结构化 ACP
   的 Agent CLI，或使用页面提供的安装/登录入口。AideWell 不含模型权重、
   模型订阅、API Key、Node/npm 或第三方 Agent CLI。由所选 Agent 自己负责
   模型登录与授权；首次验证时不要使用纯终端 Passthrough 模式，否则管家
   与 Worker 的结构化 MCP 工作交接可能不可用。
4. 创建或检查工作区的本地 Worktree executor 配置，然后建立可用的
   Coordinator、Economy、Frontier profiles。三者可以先采用同一个已配置的
   Agent/model；测试通后再分成不同模型与任务档位。同一项目现阶段有一个
   主 Coordinator 和多个 Worker。

## Codex 本地 CLI 专用启动方式

若 Settings > Agents 中 Codex 显示 profile discovery failed，且日志含
`npm error ETARGET` / `@openai/codex@^0.178.0`，通常是 npm 镜像版本
不同步，不是未检测到 Codex。官方 npm 源已确认发布该版本。
可以关闭应用，在 PowerShell 临时指定官方源（不更改全局 npm 配置）：

```powershell
$env:NPM_CONFIG_REGISTRY = 'https://registry.npmjs.org/'
.\Start-AideWell.cmd
```

如果试用包包含 `Start-AideWell-Local-Codex.cmd`，可以改为双击该文件：
它使用随包固定版本的官方 ACP 桥接程序和本机已有的 Codex CLI，不通过
npx 安装另一份 Codex。要求 Node.js 24 和 Codex CLI 已在 PATH；
若有多个版本，可先在同一 PowerShell 设置 `$env:CODEX_PATH` 为想用
的 Codex 可执行文件绝对路径，然后运行启动脚本。使用较新且与 ACP
2.16.1 兼容的 Codex（其依赖声明为 ^0.178.0）；不替换本地登录、
配置、CLI 或 npm 源。未知版本不保证协议兼容。如遇兼容问题，关闭
应用并使用原启动脚本，报告 `where.exe codex` 与 `codex --version`。
不要手动删除用户数据目录。未验证原生 Windows 实际模型会话。

## SSH 远端执行与项目

包含 `bin/agentctl-linux-amd64` 和 `bin/agentctl-linux-arm64` 的试用包可使用
同版本的 Linux SSH 会话控制服务，无需另行下载上游 Kandev helper。
在 Settings > Executors > SSH connections 中创建连接、核验远端主机指纹、
配置 SSH 密钥并测试，再创建 SSH executor profile。远端需要 SSH/SFTP、
TCP 转发、可写 home、Git 和所选 Agent CLI（若需要，应先在远端登录）。
普通 Git 任务在选择的目标机器上启动 Agent，文件和终端也在远端。
先使用可丢弃测试仓库或非敏感测试文件夹。创建 Agent Project 时：
- Scratch：选择本地或已测试的 SSH executor 作为管家，可以独立配置
  Worker 的默认和允许执行位置；管家负责分派任务、管理知识及评审。
- Existing remote folder (SSH)：选择已测试的 SSH executor 和远端已有的
  Linux 绝对目录路径。Worker 任务中的 `./source` 是原目录的实时链接；
  修改会直接作用于原文件。管家可以在本地或另一个 SSH executor，
  不会自动挂载这份远端源目录，需派 Worker 处理源文件。
- 创建项目后，管家与源目录所绑定的执行位置不可静默改动。远端路径缺失、
  被替换或绑定变更时拒绝继续，而不是转为本地路径。删除项目保留原目录。
  Remote Git source 和远端 Worker 文件的自动保存/下载尚未支持。

SSH 管家、Worker 都可以通过项目工具获取相关知识，管家能够维护
项目笔记和结构化长期记忆。在支持 ACP systemPrompt append 的 Agent
（例如兼容版本 Codex ACP）上，角色指令由框架追加到原生系统指令，
不替换 Agent 既有系统提示；其他 Agent 继续采用项目会话启动指导。
项目作用域的 MCP 权限仍由服务端验证，提示词不是权限隔离。

### 可选：Linux 常开控制端

如果希望 Windows 休眠后仍由管家协调工作，可把 Linux x64 试用包
放在有权限的 Linux 主机上，以普通用户在长期运行的 tmux 会话内启动：

```bash
tmux new -s aidewell
./Start-AideWell.sh --headless --port 3000
# Ctrl+B 再按 D：退出 tmux 界面但保留控制端
```

Windows PowerShell 中运行（替换用户名、主机名；首次连接核验主机指纹）：

```powershell
ssh -N -o ExitOnForwardFailure=yes -L 127.0.0.1:3001:127.0.0.1:3000 user@linux-host
```

浏览器打开 http://127.0.0.1:3001，即访问 Linux 控制端；不要额外启动
Windows 本地控制端，也不要对公网开放应用端口。Windows 断开 SSH 隧道
不终止 Linux 控制端；重新连接后仍是同一个数据库和项目。已有任务可
继续运行，管家能继续与 Worker 协作，但依赖队列目前仍需要明确派发，
并非已实现自动调度。Linux 主机需保持在线，远端 Agent 的登录和执行环境
仍由目标主机负责。Linux 与 Windows 本地数据库分别保存，不会自动同步。

## 2. 第一轮测试建议

先使用一个**新建的非敏感测试目录**，不要直接连接唯一一份科研数据。

- 从左侧「项目」创建 Agent Project（默认已启用；旧版手动关闭过的可在设置→系统→功能开关重新打开）。首次导览中的「任务工作流」卡片只是说明，不需要选择。选 Scratch（独立任务目录，无需选 Git 仓库）、
  Link an existing local folder（关联普通本地目录）或 Git repository。
  文件夹模式下原目录以 `./source` 关联，是**实时可写**的，不是只读副本。
  Worker 仍应把独立产物放在自己的任务目录。
- 选择刚配置的三个 profiles，给主 Coordinator 一条初始任务，例如：

  > 你负责这个科研测试项目。请让两个 Worker 分别调研方案 A 和 B，
  > 要求他们报告结论、局限和产生的文件。你评审结果后再安排一个 Worker
  > 汇总，用验收的报告作为依赖。记录经过确认的项目目标与技术决策。

- 在 **Workers** 查看独立任务；在 **Reports** 验收或要求修改。
  若需要保留本地 Worker 自有的相对路径文件，验收时勾选保留选项（单文件
  5 MiB、每报告总计 20 MiB、最多 20 个文件；外部引用不复制）。
- **Launches** 可查看管家排队的依赖任务，也可手动选前置 Worker、加入队列、
  明确派发或取消。派发时重新核验当前已验收报告与必须保留的文件；
  页面会显示启动受理、未知状态和固定输入版本。启动受理不代表执行成功。
- **Memory** 可搜索当前项目的事实、决策、目标、待解决问题、经验及已验收
  报告。Memory 的当前断言与历史版本分开；可要求 Coordinator 对确认内容
  进行结构化记录。**Project history** 可下载验收时保留的文件。
- 关闭并重新启动 AideWell，检查项目、已验收报告和 Memory 仍然存在。
  首轮试用请使用小任务；不要启动需要高额资源的训练任务或直接覆盖共享文件。

## 3. 数据、权限与预览边界

- 默认数据在 `%USERPROFILE%\.aidewell`；独立于原 Kandev。不要删除该目录
  来更新程序，也不要将它上传为公开 bug 附件，其中可能包含私人内容。
- 本地 Agent 通常拥有其系统账户的文件访问权限。项目的任务目录和逻辑
  作用域不是操作系统沙箱。不要让未知 Agent 访问敏感目录或启用高风险
  自动审批。第三方模型服务仍可能接收你的提示词及其工具读取的内容。
- 本地文件夹模式使用本地文件系统；远端已有文件夹采用独立 SSH 项目模式。Windows NTFS junction 的实际标准用户
  行为、UNC/网络共享、原生启动、真实模型 CLI 行为，需要在 Windows 环境
  另行验证；不要假定所有 Agent 或 executor 已通过测试。
- 当前依赖任务需要 Coordinator 或操作员显式派发；尚未实现自动调度。
  未知启动只允许查找已有任务，不会盲目重跑。大文件版本库、完整项目导出/
  恢复、多管家协作、远端 Git 与不可变远端产物保存、独立桌面安装器仍在后续计划中。

若遇到问题，反馈：`BUILD-INFO.txt` 的版本/commit、Windows 版本、
所用 Agent CLI/profile、复现步骤、相关脱敏错误日志及截图。不要发送
API Key、模型凭据或整个私人项目数据库。
