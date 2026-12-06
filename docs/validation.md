# M0 验证记录

日期：2026年12月6日。

阶段：已具备转入 Codespaces 继续开发的代码与配置基线，已推送 GitHub 且托管 Linux CI 通过。完整开发镜像构建与真实 Codespace 验收仍未完成，不将 CI 通过等同于开发容器已经验收。

## 已通过

| 检查 | 实际结果 |
| --- | --- |
| Windows Go 测试 | 首轮全量 25 项 pass 记录，包含 3 个授权子测试；新增工作流版本拒绝用例随后补充通过 |
| 静态检查 | go vet ./... 通过 |
| Bash 语法 | scripts 下全部脚本使用 Bash -n 检查通过 |
| Web JavaScript | node --check 通过 |
| Linux 可执行文件 | Daemon、CLI 交叉编译通过 |
| Linux 测试实际运行 | 在 WSL2 Linux 中运行交叉编译测试程序，首轮 27 项 pass 记录，包含子测试；新增工作流版本拒绝用例随后补充通过 |
| Linux HTTP 与 Unix IPC | 鉴权拒绝、审批执行、Socket Peer UID 校验、报告下载通过 |
| Daemon 重启 | 成功任务保持成功，Activity Attempt 数仍为 2 |
| 真正进程中断 | 子进程持久化 DISPATCHED 后直接退出，重启进入 UNKNOWN / NEEDS_RECONCILIATION |
| 观察与报告恢复 | 已保存观察不重新执行；报告文件先落盘、元数据未写入时可继续登记 |
| 并发准入 | 同一步骤 12 个并发派发请求只有 1 个成功，未重复消耗额度 |
| 授权 | 摘要不匹配、过期、撤销、资源不匹配、跨 Run 使用均被拒绝 |
| 取消 | 不隐藏未知操作；已获得的观察结果不会因取消被丢弃 |
| 存储 | 实际嵌入式 SQLite WAL、FTS5 建表通过；篡改报告哈希被拒绝 |
| 能力边界 | 未实现能力拒绝执行，子进程不继承测试凭证与 Git 注入环境 |
| 版本兼容 | 未识别的 Workflow 版本在派发前失败，不消耗执行额度，不调用执行器 |
| 开发容器 JSON | JSON 解析通过，镜像发布标签及 OCI 摘要已向 MCR 核验 |
| GitHub Actions 引用 | checkout 和 setup-go 的 v6 标签已解析并固定为完整提交 SHA |
| GitHub 托管 Linux CI | Ubuntu 24.04 / Go 1.27.4：gofmt、go mod tidy -diff、go mod verify、go vet、全量 race 测试、Daemon / CLI 构建全部通过 |
| 完整进程 smoke | API 未鉴权拒绝、Unix IPC、审批与执行、报告 SHA-256、Daemon 重启和无重复执行尝试全部通过 |

云端验证对应实现提交 `256fe5f245072fd88598aeafc3335347a59404d7`，由 push 自动触发；[Actions 运行记录](https://github.com/Humphrey-He/TaskOS/actions/runs/47631441720)已确认 success，verify job 耗时 1 分 44 秒。

Windows 编译器为 Go 1.27.3。Linux 运行内核为 6.6.87.2-microsoft-standard-WSL2，运行的是交叉编译的 Linux 程序；这不等于 Codespaces 自身已验证。嵌入式驱动运行时报告 SQLite 3.54.1。

Linux 专属测试覆盖单 Daemon 文件锁、Socket 当前用户校验以及 HTTP / Unix / 重启完整应用流程。M0 任务的“成功”只表示固定元数据报告工作流完成。

## 未通过或尚未执行的检查

- Docker Hub 镜像拉取遇到网络超时；开发镜像源已改为微软官方 MCR。
- MCR 清单与镜像下载可访问，但本机在镜像解压时出现底层 I/O / SIGBUS，WSL 曾出现启动错误，同时系统盘空间接近耗尽。完整 Dockerfile 构建未完成。
- 最终开发镜像的 post-create 初始化和运行脚本未在完整容器内执行。
- 项目所有者已在真实 Codespace 尝试安装 Claude Code，并反馈缓存目录权限问题；完整环境验收尚未完成。GitHub 仓库连接、代码推送和托管 Linux CI 已完成。
- 未做浏览器交互与桌面兼容性验收；API、静态资源构建和 JavaScript 语法已检查。
- Namespace、Landlock、Seccomp、cgroup 强制约束仍属于未实现能力，没有伪装成通过。

## 继续开发的第一道门禁

创建 Codespace 后先执行 bootstrap、doctor、verify，确认镜像内 Go 版本、脚本、race 检查和浏览器审批报告流程。若失败，先修复环境或当前流程，不通过增加不安全执行开关绕过。
