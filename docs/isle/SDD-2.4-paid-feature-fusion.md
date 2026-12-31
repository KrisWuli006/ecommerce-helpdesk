# 2.4 · 商业客服产品能力借鉴与融合

更新时间：2026-12-31

## 目标

在不复制商业软件代码、品牌、接口密钥或受限资料的前提下，借鉴公开产品的业务能力，升级澄屿的 Amazon 多店客服体验。

## 对照结果

| 公开产品 | 公开能力 | 澄屿融合方式 |
| --- | --- | --- |
| [eDesk Smart Inbox](https://support.edesk.com/smart-inbox) | 按订单数据自动分组和优先处理 | 已有站点队列和 SLA 倒计时；本轮加入“智能分组”：退换售后、物流发票、商品规格、订单支付。分组只基于公开预览和标签，仍要求人工核对 |
| [eDesk Message Rules](https://support.edesk.com/message-rules) | 按市场、商品、订单条件自动打标签、分配坐席 | 现阶段不自动改写平台状态。保留店铺/坐席/知识库的显式权限。后续可加入服务端规则，但必须保留版本和审计 |
| [eDesk SLA timers](https://support.edesk.com/edesk-reporting-measure/setting-sla-targets) | 倒计时、逾期、内部响应目标 | 已实现等待时间排序、站点独立 response_hours、逾期和 4 小时预警。它是内部提醒，不声称 Amazon 绩效 |
| [Gorgias filters](https://docs.gorgias.com/en-US/create-filters-for-gorgias-views-and-advanced-search-207767) | 组合条件筛选和保存视图 | 已实现店铺、我的、待接手、优先和智能分组筛选。下一步可增加可保存的团队视图 |
| [Gorgias macros](https://docs.gorgias.com/en-US/macro-actions-81913) | 宏动作、分配、标签、优先级 | 已有店铺白名单快捷语、Copilot 草稿、双图待办和人工复制。Amazon 会话保留 draft-only，不执行自动外发 |
| [ReplyDesk](https://www.replydesk.com/apps/helpdesk-for-amazon) | 多账号共享收件箱、工单优先级、自动化、订单操作 | 已实现多店队列、只读订单核验、人工草稿。退款、改订单和站内信发送没有接入 |
| [Gorgias + ChannelReply](https://helpcenter.gorgias.com/en-US/amazon-ebay-back-market-newegg-etsy-and-walmart-by-channelreply-81951) | Amazon 买家消息进帮助台线程，显示订单信息 | 澄屿采用同样的业务边界，但收件正文走每卖家×站点专属邮箱；Chatwoot Email 负责 MIME、线程和去重，SP-API 负责授权与只读查单 |
| [ChannelReply pricing](https://www.channelreply.com/pricing/channelreply) | 按消息量计费的渠道连接器 | 不复制计费模型。澄屿把跨店、权限、知识和交接作为工作空间能力 |

## 已实现的高价值部分

- 商家自己在 Amazon 官方页面登录和授权；系统不收密码、验证码或登录 Cookie。
- 商家授权、收件邮箱和坐席委托分开确认。新授权默认 0 个坐席。
- 每店独立邮箱、Email channel、Chatwoot account/inbox 校验。
- IMAP/转发收件诊断：显示邮箱路由、最新样本时间和公开来信数量；可生成 15 分钟随机测试标记。
- 真实 CE MIME 处理器验收：Message-ID 去重、In-Reply-To/References 归线、同主题无引用分离、同 ID 跨店不串单。
- SLA 倒计时、优先级、智能分组、Copilot、政策版本、双图交接和同店政策反查。
- Amazon 会话只允许编辑和复制草稿。网站会话沿用人工发送和回执台账。

## 本轮验收范围：从排队到交接

### 01 分组与视图

展示最近公开来信的预览，不按客户名分类。人工设定的交接问题优先于规则判断。退换、物流、商品、订单、发票和未分类可与店铺、负责人、内部倒计时、待核对条件独立组合。只统计已加载的真实授权会话。趋势、平台绩效与全量数据不做猜测。

保存视图以单店为边界。个人视图只有创建人可见；管理坐席可将该店视图共享给同店成员。名称由条件生成，不允许存客户姓名、搜索词、回复正文或自由文本。使用当前工作空间与绑定的完整作用域指纹，重新授权后才返回。旧视图只引用条件，不带会话 ID。团队视图中的「我的」相对于打开视图的人。

### 02 处理方案

在队列逐条查看并预览多个检查项。换码、退货、物流、商品咨询、发票按场景提供待核对条件。先显示将新增哪些检查项、哪些已存在、是否有冲突；确认后仅向本店该条会话的交接日志追加缺失项，不能覆盖已经核对的事实。问题类型不同需回会话手动更改；已解决、他人负责或未接手的会话不可写。版本冲突或失权时全部回滚。此处的“组合动作”不等于跨订单批量操作。

### 03 查证、草稿和队列负载

同一入口可以跳到原会话继续核验。按问题和未完成项续查本店政策，已变更来源不得作为旧依据。草稿不应因知识中出现商品名而写入固定的运费、尺寸或时间。规则提示与真实渠道发送分离。

负载面板从当前已加载会话统计各店待接手、临期、超时、待核对及分组占比。点击一项直接筛选，避免导出客户数据。按页加载，不显示虚构的增长率或业绩排名。

## 未包含的范围

### P1：订单工作台扩展

只读展示订单状态、履约、商品和售后动作。每个动作必须有单独授权、二次确认和服务端重查。退款和改订单放在后续版本，不和客服收件 MVP 同步上线。

### P2：多渠道连接器

按同一 channel_adapter 接入 Shopify、eBay、Walmart 等平台。每个适配器必须声明：收件来源、回复能力、订单字段、退款能力、线程键、权限模型和限流。没有完整入站接口的渠道继续使用邮箱，不伪装成原生 API。

## 验收命令

~~~bash
python3 -B deploy/chatwoot/lab.py verify
python3 -B deploy/chatwoot/lab.py verify-mail
go test -race -count=1 -tags sqlite_fts5 ./internal/amazon ./internal/support
cd frontend
npm test -- src/views/support/*.test.ts src/product/*.test.ts
~~~
