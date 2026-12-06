# TaskOS

面向任务的个人 AI 计算环境。当前交付是 **M0 / Codespaces 开发起点**，不是 V0.1 成品或完整操作系统。

## 当前可以做什么

- 创建不可变目标快照及单个 Run，展示审批、运行、失败和待协调状态。
- 将审批绑定目标、仓库、工作流版本及额度的 SHA-256 摘要。
- 使用 SQLite WAL 和事务保存状态、授权、预算消耗、执行尝试及顺序事件。
- 执行固定的两步内置流程：受限 Git 元数据检查，以及生成可校验 JSON 报告。
- 从 Web 工作台或 CLI 查看任务、审批、事件、报告和取消请求。
- 重启后继续未派发步骤、复用已保存观察；没有观察结果的已派发步骤进入 UNKNOWN，不自动重试。

**当前不调用真实模型，不应用 Patch，不运行用户提供的命令，不加载插件或 MCP Server。** 检查流程是确定性的系统内置工作流，不是模型生成的分析。模型 Provider、真实修改与沙箱后端属于下一阶段。

## 在 Codespaces 开始

1. 打开 [TaskOS GitHub 仓库](https://github.com/Humphrey-He/TaskOS)，确认 main 分支最新的 TaskOS M0 CI 通过。不要提交 .taskos-dev、令牌、数据库或 .env。
2. 从该仓库创建 Codespace，使用仓库自带的 Dev Container。
3. 等待 post-create 初始化完成。它会下载固定依赖、构建 CLI / Daemon，并建立一个独立的测试仓库。
4. 在 Codespaces 终端启动：

~~~bash
bash scripts/dev.sh
~~~

5. 新开终端，读取本次开发环境的访问令牌：

~~~bash
./bin/taskosctl token
~~~

6. 打开端口 8080 的 **Private** 转发页面，输入令牌连接工作台。创建任务时使用页面显示的默认测试仓库，审阅目标和摘要后批准。

也可以全程使用 CLI：

~~~bash
./bin/taskosctl doctor
./bin/taskosctl demo
./bin/taskosctl tasks
./bin/taskosctl get TASK_ID
./bin/taskosctl approve TASK_ID
./bin/taskosctl get TASK_ID
~~~

demo 仅创建待审批任务，不自动授予权限。TASK_ID 用实际返回值替换。查看报告可使用工作台，或运行 taskosctl artifact ARTIFACT_ID。

需要在 Codespaces 使用 Claude Code 开发时，可执行 `bash scripts/install-claude-code.sh`，然后按 [安装与登录说明](docs/codespaces-handoff.md#安装-claude-code可选) 操作。

使用星驰中转和固定模型 `gpt-6.1-sol` 时，运行 `bash scripts/init-claude.sh`；凭证通过 Codespaces Secret `XINGCHI_API_KEY` 或隐藏输入提供，详见 [中转初始化说明](docs/codespaces-handoff.md#星驰中转初始化与固定模型)。

## 无 Codespaces 时验证开发容器

~~~bash
docker build -f .devcontainer/Dockerfile -t taskos-dev:m0 .
docker run --rm -v "$PWD:/workspaces/TaskOS" -w /workspaces/TaskOS taskos-dev:m0 bash scripts/verify.sh
~~~

挂载工作目录仅用于受信任的开发及测试，不是 TaskOS 给未知代码提供的沙箱。日常开发和测试不需要 --privileged，也不挂载 Docker Socket。

## 开发命令

~~~bash
bash scripts/bootstrap.sh
bash scripts/dev.sh
bash scripts/verify.sh
go test -race ./...
~~~

Go 最低版本由 go.mod 声明，CI 的补丁版本固定为 .go-version。开发镜像采用微软官方 Go Dev Containers Bookworm 镜像，并固定发布标签和 OCI 清单摘要；进入容器后应检查 go version 与 CI 的差异。目标 Linux 发行版及沙箱验收与开发容器分开管理。

## 开发数据与配置

所有开发数据默认放在仓库下的 .taskos-dev，已加入 .gitignore：

~~~text
.taskos-dev/
  taskos.db                  状态、事件、审批、授权和预算
  api-token                  仅当前用户可读的开发访问令牌
  fixture/                   独立的 Git 测试仓库
  executor-home/             Git 检查进程的独立 HOME
  artifacts/sha256/           内容寻址报告
  runtime/taskos.sock         本次 Daemon 的 Unix Socket
  daemon.lock                内核文件锁的载体
~~~

可设置 TASKOS_DATA_DIR、TASKOS_ALLOWED_ROOTS、TASKOS_HTTP_ADDR。多个允许根目录使用当前操作系统的路径列表分隔符。默认只允许 fixture 目录。HTTP 只绑定回环地址；Codespaces 负责私有端口转发。令牌不放入 URL，不写入浏览器持久存储。

Codespace 重建通常保留 /workspaces，停止会中断进程，删除会丢失未另行保存的数据。源码须提交推送；数据库与报告须单独备份。不要把 Codespaces 用作常驻生产服务。

## 工程地图

~~~text
cmd/taskosd                用户态 Daemon
cmd/taskosctl              CLI
internal/domain           对象、状态和执行阶段
internal/store            SQLite、Migration、事务与恢复
internal/policy           目录授权与输入校验
internal/executor         固定能力、凭证清理及报告存储
internal/engine           调度与执行协议
internal/api              HTTP API、鉴权与内嵌工作台
internal/platform         Linux 锁与 Unix Socket 对端检查
internal/doctor           能力报告，不虚报沙箱通过
docs                      架构决策、状态机、协议及验收记录
~~~

先阅读 [M0 架构](docs/architecture-m0.md)、[执行语义](docs/state-and-recovery.md)、[安全范围](docs/security-m0.md)、[验证记录](docs/validation.md) 和 [Codespaces 交接](docs/codespaces-handoff.md)。

原始中文与扩展版 Word 设计稿保留在仓库根目录，作为背景资料。编码阶段遇到冲突，以 docs 中明确标记的 M0 ADR 和实现约束为当前基线，变更需更新相应 ADR。
