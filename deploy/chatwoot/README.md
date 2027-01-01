# 澄屿 · 电商客服工作台 2.4

[商家授权与委托](../../README-Seller-Access.zh-CN.md) · [咨询收件原理与验证](../../docs/isle/amazon-message-ingestion.md) · [多店邮箱与只读订单](../../README-Amazon.zh-CN.md) · [双图交接与续查](../../docs/isle/SDD-2.2-dual-graph-memory.md) · [双店绑定示例](bindings.amazon.example.json)

[本轮 SDD 与 GitHub 来源](./ITERATION-2.md) · [本轮实测](./ACCEPTANCE-2.md) · [独立访客服务](./PORTAL.md) · [分店配置](./bindings.example.json)

本目录有两种部署方式：连接现有 Chatwoot 实例，或启动一套独立的本机验收环境。**不要对现有客户库执行任何 seed 脚本。** Chatwoot 作为独立的 CE 服务管理渠道和会话；本项目直接在 WeKnora 的 Go 服务和 Vue 工作台中实现客服功能，未嵌入 Chatwoot 管理后台。

## 本机启动与验证

[在线示例](https://kriswuli006.github.io/ecommerce-helpdesk/) 使用虚构内容；运行以下命令才会启动真实网站渠道。登录信息只在本机交互终端显示。

**从源码包或本地分支首次安装**：在含 `go.mod` 的项目根目录执行下列命令。使用 macOS 或 Linux，先准备 Python 3.11+、uv、curl、Node.js 22.16+、Go 1.26+、C 编译器、Docker Compose v2，并启动 Docker。首次下载 Go/npm 依赖、CE 镜像和约 24 MB 的向量模型需要联网。不要把验收实例映射到公网。

~~~sh
python3 -B deploy/chatwoot/lab.py start
python3 -B deploy/chatwoot/lab.py account
python3 -B deploy/chatwoot/lab.py verify
python3 -B deploy/chatwoot/lab.py verify-mail
# 改了源码：重新构建并重启应用
python3 -B deploy/chatwoot/lab.py build
python3 -B deploy/chatwoot/lab.py restart
# 可选：只停本项目；保留容器卷、数据库及账号
python3 -B deploy/chatwoot/lab.py stop
~~~

- [主应用](http://127.0.0.1:18185/platform/support) 使用本机随机生成的主坐席登录。若跳到知识库，点击左侧「客服会话」。只读账号首次登录后需切到主坐席的空间，不能操作接手、解决和回复。
- [亚马逊多店](http://127.0.0.1:18185/platform/amazon) 只向已授权坐席展示。样例为美国站与英国站各两条合成邮件，使用真实 Email 收件箱和本机订单样例，不连接外部邮箱。进入 Casey → 核对订单 → 交接记忆，切换处理图与资产图；从「继续查证」回到本店检索。网站会话也可使用交接记忆。示例：青岚户外旗舰店 → 林小满 → 交接记忆 → 资产图 → 外套尺码与洗护 → 同店引用，可查看同样关联该原文的南风会话。
- [访客测试页](http://127.0.0.1:18187/) 是本站自有界面，通过独立 Go 进程调用 CE 的访客接口，不载入旧 SDK。在此提交虚构咨询，客服端选青岚店 → 未分配 → 接手 → 查知识库 → 填入最近来信 → 检索 → 查看原文 → 插入摘录 → 编辑 → 发送给客户。切回访客端查看实际回执。
- 默认端口：18185 WeKnora；18385 Chatwoot CE；18187 访客站；18735 本地 BGE 服务。PG/Redis 不映射主机端口。脚本仅在专用 Compose 项目 `weknora-chatwoot-lab` 上操作。请勿在同一 Docker context 并行启动两套同名验收环境。
- 默认数据目录为仓库同级的 `isle-desk-data/`，可设 `WK_SUPPORT_HOME` 指向仓库外的私有目录。初始化、启动、查看账号和停止必须使用同一目录。已有同名 Docker 卷时先确认它们对应原来的配置。不要分发数据目录。
- 验收环境使用本地 SQLite / FTS5、内存队列、真实 [BGE-small-zh v1.5 ONNX](https://huggingface.co/Xenova/bge-small-zh-v1.5) 和手工创建的产品说明。只实现测试所需的 Ollama 嵌入协议，不是通用 Ollama 或聊天模型；未配置聊天生成模型、文档解析服务、实盘邮件或商家渠道。普通 WeKnora 功能仍按上游部署文档另行配置。不要以演示政策回答真实顾客。

## 界面与常用操作

- 调整 `frontend/product/identity.json` 的中文名、英文名、版本，替换同目录 `mark.svg` 与 `coast.svg`，重建前端和访客二进制即可更改产品身份。浏览器回退图标为 `frontend/public/favicon.ico`；导航系统色在 `frontend/src/assets/theme/isle.css`。许可全文在用户菜单「关于产品」及访客页面底部。管理员页面仍使用真实服务商、协议和配置名称。
- 客服页 `J` / `K` 切换会话，`R` 聚焦回复，`B` 打开知识侧栏，`?` 查看帮助。正文以外 `/` 搜索队列。回复框行首 `/` 打开常用语，输入关键字、短码或用方向键，Enter 只插入，不自动外发。移动端可点按钮。等待筛选和排序只作用于已加载记录；需要更多请点「加载更多会话」。
- 查看客户消息时，可选中文字再点「用这句查知识」，核对后手动检索。宽屏能拖动资料栏边界或使用左右方向键调整。知识检索和人工发送无需聊天模型；知识库内的新文件导入、个人问答按实际模型配置启用。全局搜索是当前用户整个工作空间的范围，客服资料栏只查当前店允许的库。
- 上一版本的台账与上游新增表编号重复，当前迁移 SQLite `63` / PostgreSQL `150` 同时兼容两种既有库。2.3 在 SQLite `66` / PostgreSQL `153` 增加商家连接、授权流程与变更记录。2.2 另用 SQLite `64` / PostgreSQL `151` 增加交接锚点与台账作用域。原始密钥不会被覆盖，客服表不会重复创建。本机升级用同一个 `WK_SUPPORT_HOME` 执行 `build` 再 `restart`；仅 `start` 会复用已有构建。安装前先备份旧库，勿将源码压缩包解压到运行中的项目目录上。
- 本机脚本只为专用测试账号一次性增加四条按店区分的常用语。`verify` 预期样例中每家店至少有一个当前主坐席可回复的会话。请不要将示例账号和测试渠道当作生产配置。

### 2.4 · 队列、交接与草稿

- 2.4 新增 SQLite `67` / PostgreSQL `154` 的 `support_queue_views`。升级时请先备份数据库和当前程序，在原私有数据目录下执行 `build`、`restart` 和 `verify`。切回旧代码不要求删除视图表。
- 在「亚马逊多店 → 组合筛选」选一家店及条件，可存个人视图；管理坐席可共享给同店成员。个人、同店共享各限 12 个。多店总览只聚合本次已经加载并成功授权的页面。
- 处理方案仅向本人接手的会话添加缺失待办。点击「依据知识拟稿」后可从待核对条进入交接、从引用打开原文。填入原文或译文前复核会话、交接、来源和相关订单核对时间；变更时保留编辑区。就算复核通过也不会触发发送。
- **按店启用生成模型**：若需要生成式草稿，把本空间中已启用的 `KnowledgeQA` 模型 ID 填进对应绑定对象的 `copilot_model_id`（与 `knowledge_base_ids` 同级）。不配置时不调用聊天模型；不会改用工作空间默认模型。模型不存在、失效、类型错误或属于别的空间时退回本地规则。检索仍按当前知识库配置调用嵌入等服务。演示店请保持此项为空。
- 生成模式会把清理过的公开来信、至多三段本店资料、可用时的已核对订单尾号交给指定模型；润色/翻译仅传坐席主动选择的文本。去除常见标识并非完整匿名化，请按商家数据要求选择模型与日志策略。默认规则只识别部分中英条款，不完整的翻译不会被当作可直接填入的回复。
- 只读渠道 GET 遇到部分瞬时断连或 502/503/504 且无 Retry-After 时，等待 200 毫秒最多重试一次。401、403、429、重定向及写入操作不走此重试。

## 连接已有环境

1. 从这个分支**同时构建**前后端。支持 WeKnora 的 PostgreSQL 及 SQLite，按上游方式启用迁移，新增 `support_operations`。不需要也不允许直连 Chatwoot 数据库。Chatwoot CE 4.21.0 已联调；账号需启用 Application API，令牌为坐席用户个人 API 令牌。
2. 将 [bindings.example.json](./bindings.example.json) 复制至服务端私有目录。`tenant_id` 和 `user_id` 对应 WeKnora 当前空间及用户，`base_url` 是 Chatwoot 服务的 HTTPS 根地址（仅本机回环允许 HTTP），`account_id`、`inbox_id`、`agent_id` 均来自 Chatwoot。不要混用主键和会话 display_id。不可在两个空间复用同一收件箱，不要将旧绑定 ID 改指另一个店铺。
3. 把坐席 API 令牌放在配置目录下独立的 `*.token` 文件，文件名只用英文、数字、下划线和短横线，权限 0600。或删除 token_file、改用 `"token_env":"CHATWOOT_AGENT7"` 由进程环境注入，二者互斥。凭据不进客户端。每位客服对应本人的 Chatwoot 身份，先在其账号下验证收件箱授权。
4. 在 WeKnora 后端设置 `WEKNORA_CHATWOOT_CONFIG=/服务器私有路径/bindings.json` 并重启。容器部署需将整个配置目录以只读卷挂入应用容器，并把该环境变量加到应用容器；容器内的 127.0.0.1 不是宿主机。未指定配置或用户无绑定时，菜单隐藏。更新文件用同目录临时文件原子替换；授权变化后刷新工作台。Chatwoot 身份与收件箱校验只读缓存最长 30 秒，写操作强制刷新。
5. 先用两个坐席验证只读隔离。显式添加当前空间自有的知识库 ID；空列表不会扩大检索范围。知识库需已配置索引和嵌入模型，文档必须启用且处理完成。用当前用户已有的 WeKnora 检索和原文预览能力，不创建个人问答，不调用自动发信模型。店铺白名单只限制客服工作台检索，不会缩小用户在原生知识库中的权限；若组织要求互不可读，拆分工作空间。
6. **按需开写**：`reply:true` 允许本人负责且可回复的 open 会话发公开文字。`manage:true` 允许接手未分配会话、本人会话解决/重开、人工核对未提交；两类写都要求当前空间 Contributor 或更高。绑定只给 Viewer 时即便配置可写也降为只读。私密备注、已删除内容、系统事件、未知消息类型和附件 URL 不下发；附件只显示占位。管理团队、分配他人、私密备注编辑、附件发送及排班仍在 Chatwoot 管理。
7. 常用语：在 Chatwoot 管理后台维护纯文本，配置每家店允许的短码 `snippet_codes`（例如 `["welcome","delivery-info"]`）。最多 100 个，限英文字母、数字、下划线及连字符，首位须为字母或数字。省略/空数组代表仅内置通用语。账号级常用语只能返回当前坐席可见、当前店明确允许、当前会话可回复且不带文件、未展开变量或 HTML 的条目。请勿在不同店共用同名异义模板。
8. 测试环境使用内网固定地址和本地示例客户；生产请按自己的 HTTPS、身份、端口、审计和渠道政策部署。连接 Chatwoot 后，「发送给客户」会产生真实消息，不能继续当离线原型使用。

## 接口和数据

接口统一放在已鉴权的 `/api/v1/support`。不对 API Key 主体开放。`T=/bindings/{绑定ID}/conversations/{会话显示号}`。

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| GET | /bindings | 列出本人可用店铺和权限标志，不返回令牌 |
| GET | /bindings/{绑定ID}/conversations | scope=me/unassigned/all，status=open/resolved，page 从 1 开始 |
| GET | T 或 T/messages | 会话或公开历史；before 与 after 互斥。最新页/增量分别按 Chatwoot 的 20/100 条接口翻页 |
| POST | /bindings/{绑定ID}/amazon/views | 保存本店个人或共享视图，条件只用枚举；列表第一页返回授权视图 |
| POST | /bindings/{绑定ID}/amazon/views/{视图ID}/delete | 空对象，仅创建人删除个人视图或由本店管理坐席删除共享视图 |
| POST | T/playbook | `revision`、`version`、`recipe`、`apply`。预览时传 false；确认传 true，版本冲突不写入 |
| POST | T/copilot | `revision`，模式 draft/rewrite/translate；返回草稿、待办与复核信息，不写入渠道 |
| POST | T/copilot/review | 只回传上一步的 `review` 对象。服务器不接收草稿正文，不再次调用模型；过期返回 409，需要重新拟稿 |
| POST | /bindings/{绑定ID}/amazon/inbound | 已获委托的本店管理/核对坐席，抽查最近 3 条 open 会话的最新公开页。传 `{}` 或 `marker`，不返回正文 |
| GET | /amazon/connections | 指定商家授权人查看预配的收件地址、店铺与席位；[操作接口见 2.3](../../docs/isle/SDD-2.3-merchant-consent.md) |
| GET | T/memory | 返回当前问题、待办、核验过的政策锚点和最近处理状态，不回放聊天正文 |
| POST | T/memory | revision + version 双版本校验，只允许本人已接手的可回复或可写草稿会话 |
| POST | T/memory/recall | 按当前问题、待办检索本店知识，分开返回有效旧依据和新结果 |
| POST | T/memory/policy-cases | 从本次交接槽位反查同店本人负责的其他会话，只显示已重新授权的记录；SQLite 65 / PostgreSQL 152 加索引 |
| POST | T/amazon/order | 仅 revision；从最近公开入站邮件提取单一候选，核对后保留本地核查时间与指纹 |
| GET | T/preview | 会话的最近公开摘要和版本，活动/私密备注不下发。客户端只补齐前 8 条中缺失的摘要，同时最多 2 请求，内存缓存最长 60 秒 |
| GET | T/snippets | 当前可回复会话的常用语，仅返回短码与正文 |
| POST | T/search | query：1–300 字，先去常见敏感信息，只查本店知识库，至多 5 条。仍需人工检查，不是通用个人信息识别器 |
| GET | T/sources/{chunk_id} | 重新校验店铺、空间、知识库和文档状态，返回对应片段 |
| POST | T/claim、T/status、T/replies | 均传 revision 及请求头 Idempotency-Key（新 UUID）。status 传 open 或 resolved；replies 传 text（1–2000 字） |
| GET | T/replies/{请求号} | 查询本人操作的结果，包含状态操作 |
| POST | T/replies/{请求号}/reconcile | 未知结果确认：outcome=confirmed 时回复附 message_id；outcome=not_created 仅在管理权限且确认未发出后使用 |

同一请求键与同一内容可重读回执，改正文复用会被拒绝。同一会话的提交台账使用唯一约束排他，写前复核版本、负责人和回复状态。若崩溃，60 秒后的检查将孤立的提交记录标为待核对，不自动重发。不要让 Chatwoot 后台和集成端同时抢同一个未分配会话；预检与远端提交不是分布式原子事务。HTTP 成功代表 Chatwoot 接受，不代表任意客户渠道已送达。人工核对会查同一会话、消息号、发送者、时间与内容指纹，换过凭据的历史指纹无法直接重验，需人工对账；不可盲目解除未决锁。

「我的」默认显示当前坐席名下 open 会话。列表每 15 秒刷新；当前会话约每 5 秒取增量、每 60 秒刷新最近一页；后台标签暂停。无操作内容的请求元数据与发送台账留存。台账不保存正文；建议按组织保留期定期归档已终结操作，未决记录不得删除。客服请求关闭 body 日志，检索词和文档可能经过组织配置的模型服务，请另核对模型端与观测端策略。

## 测试与回退

[本机联调验收记录](./ACCEPTANCE-2.md)（[旧版记录](./ACCEPTANCE.md)） 区分了实测操作、自动测试和仍需在业务环境完成的检查。

~~~sh
go test -tags sqlite_fts5 -ldflags="-X google.golang.org/protobuf/reflect/protoregistry.conflictPolicy=warn" ./internal/support ./internal/router ./internal/middleware ./internal/container ./internal/portal ./cmd/portal
cd frontend
npm ci
npm run type-check
npm test -- src/views/support/*.test.ts src/product/*.test.ts
npm run check-i18n
npm run build
~~~

测试包括身份与越店隔离、私密内容剔除、消息游标、重复与并发提交、超时人工核对、检索范围和原文复核。`lab.py verify` 仅追加本地模拟核对标记，不向渠道发送或修改会话，真实访客收发另走 UI。回退先关闭 reply 和 manage，核对在途操作，将对应绑定设置 `disabled:true`，或清除配置路径并重启。切回旧版前备份新增表及数据库；down 迁移会删除台账，不作为日常停用操作。Chatwoot 仍保留消息和会话，不回放历史请求。
