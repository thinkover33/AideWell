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

## 普通任务的 SSH 执行器

包含 `bin/agentctl-linux-amd64` 和 `bin/agentctl-linux-arm64` 的试用包可使用
同版本的 Linux SSH 会话控制服务，无需另行下载上游 Kandev helper。
在 Settings > Executors > SSH connections 中创建连接、核验远端主机指纹、
配置 SSH 密钥并测试，再创建 SSH executor profile。远端需要 SSH/SFTP、
TCP 转发、可写 home、Git 和所选 Agent CLI（若需要，应先在远端登录）。
普通 Git 任务在选择的目标机器上启动 Agent，文件和终端也在远端。
先使用可丢弃测试仓库；Agent Project 的跨主机路由及关联已有远端目录
仍是下一阶段开发内容，不能把普通 SSH 任务演示当作该功能已完成。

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
  若需要保留 Worker 自有的相对路径文件，验收时勾选保留选项（单文件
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
- 普通文件夹功能只面向本地文件系统。Windows NTFS junction 的实际标准用户
  行为、UNC/网络共享、原生启动、真实模型 CLI 行为，需要在 Windows 环境
  另行验证；不要假定所有 Agent 或 executor 已通过测试。
- 当前依赖任务需要 Coordinator 或操作员显式派发；尚未实现自动调度。
  未知启动只允许查找已有任务，不会盲目重跑。大文件版本库、完整项目导出/
  恢复、多管家协作、远程执行及独立桌面安装器还处于后续开发阶段。

若遇到问题，反馈：`BUILD-INFO.txt` 的版本/commit、Windows 版本、
所用 Agent CLI/profile、复现步骤、相关脱敏错误日志及截图。不要发送
API Key、模型凭据或整个私人项目数据库。
