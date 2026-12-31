# Amazon 买家主动咨询怎么接入共享收件箱？

[多店队列演示](https://kriswuli006.github.io/ecommerce-helpdesk/amazon-seller-support/) · [商家授权演示](https://kriswuli006.github.io/ecommerce-helpdesk/amazon-seller-authorization/) · [邮箱与订单配置](../../README-Amazon.zh-CN.md) · [授权与委托](../../README-Seller-Access.zh-CN.md)

**结论：咨询正文走买家消息通知邮箱；商家授权、查单和回复是另外三件事。** 不能把「SP-API 授权成功」或「收到订单通知」当成「收到了买家提问」。

## 一、Google 查产品，GitHub 查接口和代码

2026-12-31 检索词：`Amazon seller central buyer messages email forwarding eDesk ChannelReply notification preferences buyer messages`、`亚马逊 站内信 专属邮箱 通知首选项`。公开产品帮助中心只能证明配置方式和对外行为，不据此推断其私有代码或独家 API。

| 公开资料 | 能确定的做法 | 澄屿怎样用 |
| --- | --- | --- |
| [eDesk Amazon 连接向导](https://support.edesk.com/amazon) | 每个 Amazon 渠道有自己的地址，按站点在 Buyer Messages 添加。卖家账户连接和邮件流入是不同步骤 | 每个卖家 × 市场一组绑定，参考分站点的配置方式 |
| [店小秘 Amazon 邮件管理](https://help.dianxiaomi.com/article/customerService/2391) | 先生成各站点的专属邮箱，再在卖家端设置通知。其文档明确该方式不补绑定前的邮件 | 不承诺回填站内历史；示例只收实际到达的邮件 |
| [ChannelReply 收不到买家消息时的检查](https://www.channelreply.com/help/view/not-receiving-amazon-messages) · [普通通知转发](https://www.channelreply.com/help/view/forward-amazon-notifications-to-helpdesk) | 核对卖家和国家、买家消息、投递失败，以及重复转发。单向订单通知不能替代买家会话 | 区分咨询、系统通知和退信。只启用一条主收件路径，不让两个邮箱都转到同一入口 |
| [Help Scout 对接 ChannelReply](https://docs.helpscout.com/article/663-connect-channelreply-with-help-scout-ebay-amazon-shopify-and-walmart-support) | 通过商业连接器把 Amazon 消息变为帮助台会话，并处理回信 | 如果要在客服端直接回信，可以另行评估连接器。公开资料不足以证明它能直连本项目，本版没有集成 |
| [领星售后邮件](https://www.lingxing.com/help/article/Aftersalesmail) | 店铺、国家、处理人、权限和状态放在同一个客服流程中 | 队列统一看，单条按绑定核验；不要把外部产品的双向同步能力当作本项目现状 |

### Amazon 公开接口能做什么

对照 Amazon 官方 [Messaging v1 模型](https://github.com/amzn/selling-partner-api-models/blob/036245af936731d2e4157d04ad1af93671988b69/models/messaging-api-model/messaging.json) 和 [2026-04-20 模型](https://github.com/amzn/selling-partner-api-models/blob/036245af936731d2e4157d04ad1af93671988b69/models/messaging-api-model/messaging_2026-04-20.json)，逐个检查读操作：

| 读操作 | 返回内容 |
| --- | --- |
| `getMessagingActionsForOrder` | 指定订单可用的消息动作 |
| `GetAttributes` | 订单相关属性，包括买家偏好 |
| `listAutomationConfigurations`、`getAutomationConfiguration` | 自动化配置列表或详情 |

上述四个操作没有返回买家主动发来的正文或通用站内信历史。GitHub [讨论 #5258](https://github.com/amzn/selling-partner-api-models/discussions/5258) 的社区答复也指向邮件通知，但社区讨论不是 Amazon 的正式能力承诺。[Sellers](https://developer-docs.amazon/sp-api/reference/getmarketplaceparticipations) 返回市场参与信息；[Orders](https://github.com/amzn/selling-partner-api-models/blob/036245af936731d2e4157d04ad1af93671988b69/models/orders-api-model/orders_2026-01-01.json) 用来核对已知订单，二者都不是买家收件箱。

### GitHub 上真正负责收信的代码

本机使用 Chatwoot CE 4.21.0。下表列出对应开源实现；引用上游代码时锁定 Git 提交，运行验证则以本机镜像为准。

| 环节 | 代码与用途 |
| --- | --- |
| 定时拉取 | [FetchImapEmailsJob](https://github.com/chatwoot/chatwoot/blob/611e861c3cd3b48824a7a69c2e626432bf05899d/app/jobs/inboxes/fetch_imap_emails_job.rb) 按收件箱排他拉取，区分 Google、Microsoft 和普通 IMAP |
| 先读头再读正文 | [BaseFetchEmailService](https://github.com/chatwoot/chatwoot/blob/611e861c3cd3b48824a7a69c2e626432bf05899d/app/services/imap/base_fetch_email_service.rb) 按邮件标识排除重复，再取新邮件内容。没有 Message-ID 的来信要单独检查 |
| 去重和归线 | [ImapMailbox](https://github.com/chatwoot/chatwoot/blob/611e861c3cd3b48824a7a69c2e626432bf05899d/app/mailboxes/imap/imap_mailbox.rb) 在同一 inbox 内用 Message-ID 去重，用 In-Reply-To、References 找原会话。不能只按主题或客户姓名合并 |
| 转发入口 | [EmailChannelFinder](https://github.com/chatwoot/chatwoot/blob/611e861c3cd3b48824a7a69c2e626432bf05899d/app/finders/email_channel_finder.rb) 检查收件人等头字段，匹配 email 或 forward_to_email。应避免一封信同时发往两个店的地址，也不要仅靠同邮箱的 + 标签来隔离站点 |
| 邮件解析 | [MailPresenter](https://github.com/chatwoot/chatwoot/blob/611e861c3cd3b48824a7a69c2e626432bf05899d/app/presenters/mail_presenter.rb) 解析正文和回复地址。转发器若重写回复地址，需先检查原始路由 |
| 另一套实现 | [FreeScout 邮件拉取](https://github.com/freescout-help-desk/freescout/wiki/Fetching-Emails) · [相同 Message-ID 引起漏收的报告](https://github.com/freescout-help-desk/freescout/issues/5591)。作为多邮箱去重测试的参考，不引入第二套收信器 |

## 二、给一家店实际接起来

~~~text
卖家 A · US → 专属邮箱 A-US → Email inbox 32 → 本店客服与本店知识
卖家 A · UK → 专属邮箱 A-UK → Email inbox 33 → 本店客服与本店知识
卖家 B · US → 专属邮箱 B-US → Email inbox 34 → 独立商家工作空间
~~~

1. **准备邮箱。** 每个卖家、站点使用独立地址。按[Chatwoot 邮件渠道配置](https://www.chatwoot.com/hc/user-guide/articles/1677843043-how-to-setup-an-email-channel)二选一：将专属邮箱通过 IMAP 接入独立 Email inbox，或者在已部署入站邮件服务的前提下，让专属邮箱转发到渠道生成的内部转发地址。`amazon.mailbox` 填渠道的公开收件地址，不填内部转发地址。生产部署需确保收件进程能访问邮箱；本地 Compose 是隔离实验室，不默认允许外部邮箱连接。
2. **先做普通邮件测试。** 绑定、委托坐席后，从「亚马逊多店」筛选单店 →「用一封普通测试邮件验证路由」。外部测试邮箱发一封全新邮件，正文只有生成的随机标记，不加签名。15 分钟内检查。命中证明邮箱 → 渠道 → 工作台这段可用，不证明 Amazon 已投递。
3. **绑定买家消息通知。** 商家登录对应 Seller Central，先切对国家和卖家，打开 Settings → Notification Preferences → Messaging → Edit。在 Buyer Messages 添加该店地址，按目标站点页面要求保存或确认。保留必要原有通知人，防止同一消息被多条规则重复转发。不要把退款、发货、投递失败等单向通知当成买家问题。参见 [Amazon 买卖家消息帮助](https://sellercentral.amazon.com/help/hub/reference/external/G200383320) 和 [ChannelReply 实际配置页](https://www.channelreply.com/help/view/not-receiving-amazon-messages)。
4. **再比对一条真实咨询。** 确认卖家消息中心里确有买家问题，再检查邮箱、渠道、澄屿三处到达时间与正文。对照同一封的追问是否在同一会话，另一店是否看不到。不能靠 From 域名、订单号或客户名称单独证明发件人身份。若未收到，按这四站依次检查，不要先重做 SP-API 授权。
5. **核对和回复。** 售前咨询可能没有订单号，仍可接待和检索；不要硬猜订单。只有主动点击查单才提取公开来信的唯一订单候选，再核对授权、市场和返回值。回复在卖家平台或已获许可的邮件客户端人工发出。核对实际发送状态后，再处理内部会话。

## 三、代码如何落到澄屿

- [商家页面](../../frontend/src/views/support/AmazonConnections.vue)：仅指定授权人可查看服务器预配的收件地址。该地址不是系统自动购买或生成的真实邮箱。授权、邮箱和席位三个状态独立。
- [渠道检测](../../internal/support/inbound.go) 与 [前端组件](../../frontend/src/views/support/InboundCheck.vue)：获准坐席调用 `POST /api/v1/support/bindings/{binding}/amazon/inbound`，传 `{}` 或仅传 `marker`。核对绑定账号、收件箱类型、邮箱，抽查第一页最多 3 条 open 会话的最新公开消息，显示数量与时间。若上游未公开 IMAP 状态，不猜测。检测不下发邮件正文、买家或通道密钥。
- 标记必须为 `ISLE-CHECK-` 后接 16 位大写十六进制字符，只比较最近 15 分钟**完整正文**，不接受任意检索词。不存在命中不等于未到达：归档、自动分配、标签、签名、转发改写或高流量都可能让这封信不在样本中。
- [客服适配器](../../internal/support/client.go)：按绑定和渠道权限读取公开来信，隐藏已删除、私密内容和原始邮箱/完整 Amazon 格式订单号，不下发原始邮件头及私有 HTML 对象。自由文本仍可能包含地址等信息，不宣称完全脱敏。双图不复制聊天正文。
- [订单核对](../../internal/support/amazon.go)：`inbox` 只收邮件；`oauth` 和 `sp-api` 按授权只读核对；`demo` 仅本机固定样例。工作台不会自动登录卖家后台，不抓取网页，不自动退款或发信。

## 四、可复现验收

~~~bash
python3 -B deploy/chatwoot/lab.py start
python3 -B deploy/chatwoot/lab.py verify
python3 -B deploy/chatwoot/lab.py verify-mail
go test -race -count=1 -tags sqlite_fts5 ./internal/amazon ./internal/support
~~~

[邮件实验](../../deploy/chatwoot/verify_inbound.rb) 在隔离 CE 容器里用合成邮件字节代替外部 IMAP 网络，真实执行取头、解析、归并与去重，事务结束回滚。13 个断言验证了：美英地址分流、重复抓取不再取正文、multipart 正文、Reply-To、两种追问归并、同主题分离、跨店相同 ID、外店引用隔离和回滚。它**不是**真实 Amazon、外部 IMAP 登录或 SMTP 的实盘测试。

未验证：实际站点的通知模板与到达率、完整附件处理、域名验证、平台邮箱发送许可、退信和回复回写、历史回补、长时间大邮箱负载。
