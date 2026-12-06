# M0 架构与 Codespaces 交付边界

## 范围

本阶段目标是一个能在可复现 Linux 开发容器中启动、查看、审批、执行并恢复任务的最小纵向流程。完整代码修改产品仍是 V0.1 目标。本阶段不以虚构模型响应或命令执行冒充完成 AI 修改代码。

实际执行流程为 repository.inspect/v1 → artifact.report/v1。前者只读取授权仓库的 Git 根路径、HEAD 和已跟踪文件状态；后者根据已经提交的观察生成 JSON 报告。任意 capability 名称、Shell、Patch 和插件均不能从 API 输入进入执行器。

## ADR-M0-001：先交付安全范围清晰的纵向流程

状态：Accepted。

不在安全边界完成前运行模型生成的代码。M0 不需要模型 Key、数据库服务器、Redis、消息队列、Node 或 Rust。它不实现完整内核沙箱，显式禁用需要该沙箱的能力。允许根目录是用户配置的、受信任开发仓库范围；它不能抵抗已控制当前 Linux 用户的攻击者。

## ADR-M0-002：确定性工作流与双层状态

状态：Accepted。

Task 和 Run 使用用户可见生命周期；Activity 使用持久化执行阶段。不存在 OBSERVING 与 OBSERVED 的混用。每个 Task 在 M0 只有一个不可变 Run；未来 Task Revision / Rerun 必须通过 Schema Migration 增加，不能让旧查询静默更新历史 Run。

审批内容摘要固定包含目标、规范化仓库路径、工作流版本和额度。数据库版本、工作流版本及能力版本分别管理。

## ADR-M0-003：本地事务与外部不确定性

状态：Accepted。

SQLite 状态投影与事件在同一事务提交。派发事务同时复核 Grant、消耗授权调用额度、扣减工作流 Activity 额度、建立 Attempt、更新阶段和追加事件。操作标识属于 Activity，跨 Attempt 稳定；dispatch_id 属于某次尝试。

M0 单工作进程、单工作流工作线程。Daemon 必须持有 Linux flock，避免两个进程同时恢复和调度同一数据目录。SQLite 单连接与短事务串行化数据库准入，不替代多进程所有权锁。

预算在派发前一次性消耗一个 Activity 单位。它是保守、可重启恢复的额度账本，不是 Token / 费用结算系统。未来模型预算引入独立 reserve / settle / release，不推迟到并行模型调用之后补做。

## ADR-M0-004：双入口、同一应用边界

状态：Accepted。

Daemon 同时提供当前用户的 Unix Socket 和回环 HTTP。CLI 默认使用 Unix Socket；Web 通过 Codespaces 私有端口访问回环 HTTP。两者使用同一 Handler 和 API Token，Unix Socket 额外检查 Peer UID。

API Token 从操作系统随机源生成，文件权限 0600；仅显式运行 CLI token 命令时显示。Web 将令牌保存在当前页面内存中，不放 URL、Cookie、localStorage 或 sessionStorage。API 禁止跨来源写请求，不提供宽泛 CORS。

## ADR-M0-005：数据与环境可重建

状态：Accepted。

Dev Container 只准备开发工具。post-create 构建程序及测试 fixture，不自动执行任何任务。端口只用于开发工作台，必须保持 Private。

开发数据落入 /workspaces 内已忽略的 .taskos-dev；原生安装的 XDG 路径、systemd 与桌面凭证集成暂未实现，不能把当前开发路径说成正式安装布局。

## 不可变性与数据结构

Migration 001 管理 tasks、workflow_runs、activities、activity_attempts、approvals、permission_grants、task_events、artifacts。字段与唯一约束以 internal/store/migrations 中的 SQL 为准。

事件序号在 Task 内唯一递增。Activity 的 operation_id 全局唯一，Attempt 具有独立 dispatch_id 与步内序号。审批与 Run 一一绑定，报告元数据按 Activity 与内容哈希去重。

本阶段没有通用审批策略 DSL、真实 Provider、资源调度器、全局 Context、通用 Capability 安装或工作流编辑器。后续实现必须通过当前准入与审计边界，不新增旁路。
