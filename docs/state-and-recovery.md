# 状态与恢复协议

## Task / Run 生命周期

WAITING_APPROVAL → READY → RUNNING → SUCCEEDED 或 FAILED。

READY 与 WAITING_APPROVAL 可直接取消。运行中取消先进入 CANCELLING，在 Activity 边界结束；不强行宣称在途外部副作用已经撤销。状态未知进入 NEEDS_RECONCILIATION，M0 不提供“忽略未知并重试”按钮。

M0 的 Task 状态是当前唯一 Run 的投影。Activity 阶段与 Task 状态属于不同字段和不同含义。

运行时只接受已实现的 Workflow 版本；遇到未知版本先失败并停止派发，不用当前代码静默解释旧的或未知的执行定义。

## Activity 执行阶段

PENDING → PREPARED → AUTHORIZED → DISPATCHED → OBSERVED → VERIFIED → COMMITTED。

- PREPARED：步骤已经持久化，能力来自固定工作流。
- AUTHORIZED：进入授权阶段；真正的到期、撤销、范围及额度复核仍在派发事务执行。
- DISPATCHED：Attempt 已登记、额度已扣减，不能据此认定操作成功。
- OBSERVED：执行结果已持久化，包括失败结果；之后不重新调用执行器。
- VERIFIED：通过固定能力的确定性检查。
- COMMITTED：步骤已完成。Run 只有在所有步骤 COMMITTED 后才成功。
- UNKNOWN：曾经派发，但崩溃时没有可靠结果。保持原操作标识和 Attempt，不自动重发。

Activity 阶段只描述最后到达的协议阶段。Run FAILED 时，导致失败的 Activity 可以停在 OBSERVED，例如观察到命令错误。错误不是另一个隐式成功阶段。

## 启动恢复

| 最后持久化情况 | 恢复动作 |
| --- | --- |
| RUNNING，无 DISPATCHED 步骤 | 回到 READY，从保存的阶段继续 |
| OBSERVED 或 VERIFIED | 复用保存的结果，继续核验、产物登记或提交，不再次执行 |
| 全部 COMMITTED，Run 尚未成功 | 恢复后只提交 Run 成功 |
| DISPATCHED，无观察结果 | 步骤 UNKNOWN，Run NEEDS_RECONCILIATION，撤销剩余授权 |
| CANCELLING 且没有未知步骤 | 完成取消 |
| 终态 | 不重新派发 |

进程上下文被中断时，不在退出路径猜测在途执行是否完成。重启扫描按实际持久化阶段决定后续状态。

## 文件与数据库边界

报告以内容哈希寻址，JSON 先去除非语义空白，使观察序列化前后的报告字节一致；随后使用临时文件、文件同步、重命名及 Linux 父目录同步，再登记数据库引用。文件操作与数据库不是同一事务；重复登记必须去重。已经保存的观察可重建同一报告。

M0 不自动清除孤儿产物，避免误删尚在恢复的内容。通用 GC、损坏产物修复、备份命令和复杂补偿是下一阶段；读取报告时必须校验路径范围与内容哈希。
