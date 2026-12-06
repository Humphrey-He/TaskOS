# Codespaces 交接

## 当前交付物

- Go 模块、锁定依赖和实际可运行的 M0 内置工作流。
- 开发容器 Dockerfile / devcontainer.json。
- Linux CI、构建、fixture、doctor 和验证脚本。
- CLI、HTTP / Unix API、Web 工作台。
- 架构 ADR、状态与恢复协议、安全范围、API、验证记录和下一阶段任务。

本地 Git 仓库已初始化为 main。没有擅自选择 GitHub 所属账户、公开性、目标仓库或启动计费云环境。

## 发布到 GitHub

先选择目标仓库，建议项目早期使用私有仓库。确认 .taskos-dev、.build、bin、数据库和凭证没有进入提交。

在项目目录检查并提交代码，然后关联目标仓库并推送 main。提交使用你自己的 Git 身份，不在项目中设置虚构作者信息。仓库地址由项目所有者确定。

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

## 环境和成本

M0 不需要模型 API Key、GPU、远程数据库或常驻云服务器。Codespaces 停止会中断进程；删除环境会失去没有推送或备份的数据。不要依赖开发环境持续运行后台生产任务。

完整代码修改流程、真实 Provider 和受控测试命令需要先完成 docs/next-phase.md 的安全门禁。
