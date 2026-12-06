# M0 API

HTTP 和 Unix Socket 使用相同 API。管理接口要求 Authorization: Bearer TOKEN；healthz 不包含路径或凭证。POST 接受单个 JSON 对象，最大 16 KiB，拒绝未知字段。

| 方法与路径 | 输入或结果 |
| --- | --- |
| GET /healthz | 进程健康与阶段，不代表沙箱可用 |
| GET /api/system | 受鉴权的配置范围和 doctor 报告 |
| GET /api/tasks | 最近 200 个任务，当前不提供分页游标 |
| POST /api/tasks | goal、repository、activity_budget；创建 WAITING_APPROVAL |
| GET /api/tasks/{id} | Task、Activities、Events、Artifacts |
| POST /api/tasks/{id}/approve | intent_digest，必须与当前不可变计划完全相符 |
| POST /api/tasks/{id}/cancel | 空对象；运行中在边界收敛，不保证瞬时停止 |
| GET /api/artifacts/{id} | 经过路径和哈希校验的 JSON 报告 |

goal 在 M0 是报告标题。固定验收条件是：仓库元数据观察有效、JSON 报告可持久化且可校验、所有步骤提交。SUCCEEDED 不代表系统已理解并完成任意自然语言目标。

状态和错误均采用稳定字符串。错误响应包含 error.code、error.message、error.request_id。数据库及外部工具的原始错误不直接返回给调用者。

M0 不接受模型、命令、Patch、插件名称、任意 Workflow 或外部 URL 参数。
