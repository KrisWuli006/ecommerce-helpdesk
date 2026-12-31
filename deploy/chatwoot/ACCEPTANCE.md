> **历史记录 · v1**。当前版本请看 [澄屿 2.0](./ACCEPTANCE-2.md)，访客端与迁移编号以新版为准。

# WeKnora × Chatwoot｜本机联调验收

**2026-12-31 · 本机测试环境通过**。WeKnora 基线 `b93d9e90055a7c7ba68c79d7acd98e3a6c6807de`，融合分支 `feature/chatwoot-workspace`。上游消息服务使用 `chatwoot/chatwoot:v4.21.0-ce`。本文记录已测范围，不是生产上线批准。

## 现在就试

1. 已启动时直接进 [客服会话](http://127.0.0.1:18185/platform/support)。在本地运行 `python3 -B deploy/chatwoot/lab.py account` 查看主坐席登录信息。其他机器按[从源码启动](./README.md)操作。
2. 用[网站访客端](http://127.0.0.1:18187/)问「山岚外套 M 码胸围是多少？」。首次会话在青岚户外旗舰店的「未分配」中；若沿用浏览器内已有会话，查看「我的」或「全部」。可点刷新按钮，不必等轮询。
3. 接手未分配会话，点「尺码与版型」或「查知识库」，核对原文。点「插入摘录」后先编辑，再点「插入回复框」。此时访客不应看到回复。核对店铺与顾客，点「发送给客户」，再回访客页查看。
4. 切换到栖木家居生活馆，打开店内会话，检索「换货运费」。两店示例政策不同，结果不应混用。只读账号先切换到主坐席工作空间，应该只能看青岚店，没有回复权限。

## 实际业务路径

| 检查 | 方法与结果 |
| --- | --- |
| 真实网页收发 | Chatwoot WebWidget → WeKnora 接手、查询、插入、人工编辑 → WebWidget。测试会话 #9，客服消息 #33。插入阶段访客看不到，发出后收到 1 条；复查工作台显示「已读」。这不是通用渠道的送达承诺。 |
| 业务操作 | 会话 #4 的确认窗取消、解决、重新打开均实测，已恢复处理中。会话 #6 同一个请求号重复提交返回同一消息 #27；旧版本配新请求号返回 HTTP 409；人工引用知识后发送的另一条消息为 #28。编号只对本次数据有效。 |
| 身份与权限 | 2 位测试坐席、2 个独立网站收件箱。主坐席可看两店；只读坐席只能看青岚。在另一个空间没有绑定。跨店查会话、片段或尝试越权被拒绝。测试内部备注未进入列表或公开时间线。 |
| 知识与草稿 | 当前工作空间绑定 2 个库、5 篇完成索引的示例文档。真实 BGE-small-zh v1.5 向量检索、原文片段及 WeKnora 原生文档定位均已验证。#6 留草稿，切换 #4 显示空白；返回 #6 恢复原稿，随后清空，未发送。 |
| 界面 | 浅色、深色、折叠侧栏、手机 390 × 844 的列表与详情切换、按 Esc 收回导航。窄屏实测页面宽 390 px，无横向溢出。 |

## 自动检查与独立复验

- `python3 -B deploy/chatwoot/lab.py verify`：**22/22 通过**。只读检查会登录本机测试账号，不会向 Chatwoot 写入消息。覆盖匿名拒绝、两店范围、主坐席/只读、私密内容过滤、来源和发送台账结构。
- 本机四个服务健康检查通过。重复执行 `start`、执行 `restart` 后仍通过，消息与绑定保留。另用独立 Compose 项目、不同回环端口、全新数据库验证首次初始化，复用已编译产物和校验过的模型，初始及写入后均通过 22 项检查。临时环境已清理。
- 独立环境中，两店各对同一会话版本**并发提交 4 次**：每店仅 1 次被接受，其余 3 次返回 409；回读上游每店仅多出 1 条公开回复。另测同键重读、同键改正文、过期版本、反复解决/重开、运行中停用及恢复单店。取消绑定时另一店仍可访问，恢复没有重放历史操作。
- 复验中发现 Chatwoot 异步产生的分配事件会误判为新来信。现优先用经可见性过滤的非活动消息识别变化，负责人、状态、回复许可和新顾客消息仍受版本检查。另修复了后台积压超过一页时可能出现的历史断档。
- Go：`internal/support` 17 个顶层测试，另含转派、结案、渠道关闭和新增消息等子用例；`internal/router`、`internal/middleware`、`internal/container` 与支持包均通过。`go test -race` 和 `go vet` 对支持包通过。121 条公开消息双向翻页、私密/删除过滤、429、超时或未知结果核对、崩溃遗留锁均在测试夹具中验证，不冒充实际断网演练。
- Vue：6 个客服状态测试、18 个国际化检查、`npm run type-check` 和生产构建通过。构建有上游大分块提示。菜单提供 6 种语言，客服页正文提供中英文。
- 数据层：实际工作台使用 SQLite / FTS5；SQLite 迁移升降级通过。PostgreSQL 上在独立事务中验证建表、索引和降级后回滚；未将整套 WeKnora 切到 PostgreSQL 做业务压测。

~~~sh
# 从源码根目录执行；环境准备见 README
python3 -B deploy/chatwoot/lab.py status
python3 -B deploy/chatwoot/lab.py verify
go test -count=1 -tags sqlite_fts5 -ldflags="-X google.golang.org/protobuf/reflect/protoregistry.conflictPolicy=warn" ./internal/router ./internal/support ./internal/middleware ./internal/container
go test -race -count=1 -tags sqlite_fts5 ./internal/support
go vet -tags sqlite_fts5 ./internal/support
(cd frontend && npm test -- src/views/support/state.test.ts && npm run check-i18n && npm run type-check)
# 仅改动源码或首次构建时需要重建
python3 -B deploy/chatwoot/lab.py build
python3 -B deploy/chatwoot/lab.py restart
~~~

## 与 SDD 的关系及交付边界

- 覆盖 SDD v0.1 的 M1–M3 主路径，另实现了接手和本人会话的解决/重开。绑定和成员配置采用服务端 JSON 与独立凭据，发送与状态操作共用 `support_operations` 台账，不复制联系人数据库。实际路径和参数以[接口说明](./README.md#接口和数据)为准。
- 本机运行的是真实 Chatwoot CE 和 WeKnora，使用虚构店铺、知识与访客。尚未接入真实商家、订单退款或第三方电商平台。团队分配、内部备注编辑、排班、其他渠道配置和附件处理仍由 Chatwoot 提供。未启用 M4 模型草稿、自动发送、聊天模型或 DocReader。
- 上线前需独立完成实际店铺、服务地址、坐席和知识库绑定，先只读再放开回复；检查 HTTPS、凭据轮换、日志/观测脱敏、备份、留存及待核对操作责任人。10 坐席 30 分钟性能目标、外部渠道回执和生产故障演练未在本机验收中推定通过。

## 停用和回退

本机运行 `python3 -B deploy/chatwoot/lab.py stop`，保留数据库与卷。业务环境先将 `reply`、`manage` 设为 `false`，核对在途操作，再对指定绑定设 `disabled: true` 或删除服务端配置路径并重启。回退代码时先备份数据库及台账，使用原版前后端。无需回放消息；不要为了停用执行删表迁移。
