# Codespaces 交接

## 当前交付物

- Go 模块、锁定依赖和实际可运行的 M0 内置工作流。
- 开发容器 Dockerfile / devcontainer.json。
- Linux CI、构建、fixture、doctor 和验证脚本。
- CLI、HTTP / Unix API、Web 工作台。
- 架构 ADR、状态与恢复协议、安全范围、API、验证记录和下一阶段任务。

代码已按项目所有者指定推送至 [Humphrey-He/TaskOS](https://github.com/Humphrey-He/TaskOS) 的 main 分支；保留远端初始化提交和 LICENSE。真实 Codespace 已开始使用，完整环境验收仍待完成。

## GitHub 与 CI

后续在当前仓库提交并推送开发改动。确认 .taskos-dev、.build、bin、数据库和凭证没有进入提交。

每次 push 或 pull request 自动触发 [TaskOS M0 CI](https://github.com/Humphrey-He/TaskOS/actions/workflows/ci.yml)，也支持手动触发。Ubuntu 24.04 runner 使用 .go-version 指定的 Go 补丁版本，运行格式检查、依赖一致性检查、go vet、race 测试、Daemon / CLI 构建和完整进程 smoke。当前 M0 不需要配置模型或部署 Secrets。

CI 直接在 GitHub 托管 Linux runner 上执行；通过该流程不代表开发容器镜像或真实 Codespace 已验收。完整镜像与浏览器流程仍按下面步骤核验。

从 GitHub 仓库的 Code / Codespaces 入口创建环境，选择本仓库的 TaskOS M0 配置。首次镜像和模块下载需要网络。

## 第一次进入

~~~bash
bash scripts/bootstrap.sh
bash scripts/verify.sh
bash scripts/dev.sh
~~~

bootstrap 是 post-create 的默认动作，完成后无需重复；上面的第一行供初始化失败后修复重试使用。verify 会执行 race 检查及真实进程 smoke；dev 会前台运行 Daemon。

另开终端：

~~~bash
./bin/taskosctl doctor
./bin/taskosctl token
~~~

端口 8080 保持 Private，在浏览器页面输入令牌。不要把令牌放 URL 或截图。

创建测试仓库检查任务，批准后确认：

1. 活动按 PREPARED、AUTHORIZED、DISPATCHED、OBSERVED、VERIFIED、COMMITTED 演进。
2. 得到 SUCCEEDED 和可下载的 JSON 报告。
3. 报告哈希与产物元数据一致。
4. 重启 Daemon 后任务仍可查看，未增加执行尝试。
5. doctor 对未实现沙箱仍显示 UNVERIFIED / UNSUPPORTED。

## 安装 Claude Code（可选）

在 Codespaces 的项目根目录，用普通 vscode 用户运行：

~~~bash
bash scripts/install-claude-code.sh
export PATH="$HOME/.local/bin:$PATH"
claude
~~~

脚本下载并执行 [Anthropic 官方原生安装器](https://code.claude.com/docs/en/setup)，默认选择 stable，也可运行 `bash scripts/install-claude-code.sh latest` 或传入具体的 X.Y.Z 版本。用普通用户运行整个脚本，无需 npm；安装器管理用户目录下的程序，脚本为后续 Bash 终端补充 PATH。当前终端需要执行上面的 export，或重新打开终端。

若旧 Codespace 提示 `EACCES: permission denied, mkdir '/home/vscode/.cache/claude'`，先 `git pull --ff-only`，再重新运行安装脚本。脚本会先检查 `.cache` 和 `.cache/claude` 的写权限；仅在目录归 root 且不可写时，尝试通过密码免输的 sudo 修复该目录自身的所有者，不递归修改文件。新镜像已修正 `.cache` 父目录的所有者，已有 Codespace 无需为此重建。若环境不允许该修复，脚本会在下载前报错退出。

首次启动 claude 后，按终端提示在浏览器完成你自己的账号授权。安装脚本不代为登录、不保存 API Key；若选择 API Key 认证，将 ANTHROPIC_API_KEY 配置为 Codespaces Secret，避免写入仓库。Claude Code 的授权或 API 费用独立于 GitHub Codespaces 和 TaskOS。

这是可选开发工具，bootstrap 不会自动安装。容器重建后若程序不存在，可重新运行脚本。CI 检查 Bash 语法，并用临时目录复现 root 缓存权限问题，验证定点修复及保护无关文件的行为；不下载 Claude Code 或发起模型请求。

## 星驰中转初始化与固定模型

使用 `scripts/init-claude.sh` 启动 Claude Code，预设网关为 `https://api.xingchiapi.com`，启动模型为 `gpt-6.1-sol`。脚本将主模型、sonnet / opus / haiku / fable 别名和子代理默认模型统一到该 ID；配置作用于本次启动，不覆盖全局 Claude 设置。每次使用此入口启动即可，若 CLI 未安装会先调用本仓库的安装脚本。

在 GitHub 个人 Settings → Codespaces → Secrets 中创建 `XINGCHI_API_KEY`，值填写中转站新生成的 Key，并授权 TaskOS 仓库使用。停止再启动现有 Codespace，让 Secret 注入环境。也可不配置 Secret，在运行脚本时通过隐藏提示输入 Key：

~~~bash
bash scripts/init-claude.sh
~~~

Key 仅进入本次会话的环境变量，不写入脚本、Git 或用户配置文件。只读取专用于该站的 XINGCHI_API_KEY，不自动复用其他服务的 Key。若 Key 曾粘贴到聊天或公开位置，应先撤销并重新生成。

提供的 `/v1` 是 API 路径前缀，Claude Code 请求会追加 `/v1/messages`，因此此脚本使用域名根地址，避免重复路径。中转站必须在该接口支持 `gpt-6.1-sol`，并提供 Claude Code 所需的 Anthropic Messages、流式和工具调用兼容；仅支持 OpenAI 接口时，这个初始化脚本不能完成协议转换。模型名配置不代表已验证中转站实际提供的模型。

进入 CLI 后用 `/status` 核对地址、认证来源与模型。CI 使用替代命令检查环境变量、模型设置、缺少凭证的报错和日志不泄露凭证，不调用中转站或消耗模型额度。

## 环境和成本

M0 不需要模型 API Key、GPU、远程数据库或常驻云服务器。Codespaces 停止会中断进程；删除环境会失去没有推送或备份的数据。不要依赖开发环境持续运行后台生产任务。

完整代码修改流程、真实 Provider 和受控测试命令需要先完成 docs/next-phase.md 的安全门禁。
