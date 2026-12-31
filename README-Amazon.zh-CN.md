# 亚马逊多店铺客服：一个队列处理不同站点的买家邮件

[开源电商客服系统](README.md) · [English](README-Amazon.md) · [试用美国站与英国站示例](https://kriswuli006.github.io/ecommerce-helpdesk/amazon-seller-support/) · [商家授权](README-Seller-Access.zh-CN.md) · [双图交接](docs/isle/SDD-2.2-dual-graph-memory.md)

澄屿把多家店的待处理邮件排进同一张表。点开会话后，店铺、知识库、站点和订单权限跟着切换。美国站问外套换码，英国站问台灯取件，两个客服可以在各自权限内接手、查证、留待办。

![亚马逊多店客服待办：按站点、负责人和内部响应期限排队](docs/public/showcase/amazon-queue.png)

[买家消息怎么进来？查看 Google 产品对比、GitHub 源码与收件验收](docs/isle/amazon-message-ingestion.md)

## 三条链路不要混用

| 目的 | 实际接入 | 边界 |
| --- | --- | --- |
| 收到买家来信 | 每个卖家 × 站点一个经核实的邮箱，接入独立 [Chatwoot Email 收件箱](https://www.chatwoot.com/hc/user-guide/articles/1677843043-how-to-setup-an-email-channel) | 可见范围是邮箱实际收到并导入的消息，不是 Seller Central 完整历史 |
| 核对订单 | 负责人点击后由服务端调用 [Orders 2026-01-01](https://github.com/amzn/selling-partner-api-models/blob/036245af936731d2e4157d04ad1af93671988b69/models/orders-api-model/orders_2026-01-01.json) | 不接受客户端订单号，不请求姓名、地址、付款信息；不修改订单、不退款 |
| 发出回复 | 人工复核并复制草稿，在对应站点的 Seller Central 或已允许的邮件客户端完成 | 工作台不会代发 Amazon 消息，标记解决也不会更改卖家平台回复状态 |

[Messaging API](https://developer-docs.amazon.com/sp-api/docs/messaging-api) 的订单动作和[自动答复配置模型](https://github.com/amzn/selling-partner-api-models/blob/036245af936731d2e4157d04ad1af93671988b69/models/messaging-api-model/messaging_2026-04-20.json)不能替代通用收件箱。参见[开发者关于入站消息的讨论](https://github.com/amzn/selling-partner-api-models/discussions/5258)。配置收件和回复权限先核实目标站点的[邮件客户端说明](https://sellercentral.amazon.com/help/hub/reference/external/G200383320)和[许可地址](https://sellercentral.amazon.com/gp/help/external/G201054220?locale=en-US)。

## 不用商家账号，先验证两家模拟店

按[快速启动](README.md#快速启动)启动独立的本机环境。用主坐席打开 [多店队列](http://127.0.0.1:18185/platform/amazon)。

1. 选「我负责的」。美国站 Casey 的订单候选在主题中，点击「核对订单」显示尾号 1001、FBM、1 件。英国站 Jamie 的候选在正文中，返回 2002、FBA、2 件。
2. 打开「交接记忆」→「处理图」查看缺少的条件。切到「资产图」，点政策节点检查原文，然后点「继续查证」。新检索结果和已经复核的政策分开显示。
3. 输入草稿。此处只能复制，不能使用网站会话的「发送给客户」。到「待接手」查看没有订单号的咨询，不能猜测订单。
4. 在多店队列筛选单店，点「检查收件」。模拟店只展示本地导入数量和最新来信时间；实际邮箱可生成一次普通邮件测试标记。
5. `python3 -B deploy/chatwoot/lab.py verify` 检查权限、投影、去重、订单和交接。会在本机追加两条模拟核对记录，不给渠道发消息。

本机用真实 CE 邮件处理器导入合成 MIME，重复投递同一个 Message-ID 验证去重；未连接外部 IMAP、SMTP 或真实卖家。订单来自固定样例，实盘适配器通过隔离契约测试。内部提醒取自 `waiting_since + response_hours`，默认 24 小时，剩余 4 小时内标为优先。计数只覆盖已加载的 open 会话，不能推断平台绩效。

![手动核对订单，恢复本店政策依据后编辑草稿](docs/public/showcase/amazon-order.png)

## 接入已有邮箱和卖家账号

**先收件，再开订单查询。** 不要在已有商家库运行本机 seed。

1. 在每个目标站点核验邮件通知和可回复的账户。在 Seller Central → Settings → Notification Preferences → Messaging → Buyer Messages 添加本店独立地址。用一封可辨识的测试邮件确认只有预期店铺收到；若转发丢失站点、主题或身份，先修复路由，不根据买家姓名猜店。
2. 在渠道服务为每个目的邮箱创建一个 Email 收件箱，配置 IMAP 或转发。邮箱必须与该收件箱 API 返回的 email 相符。关闭未经审核的自动回复、CSAT 和渠道侧外发规则。客服须在渠道服务有对应收件箱访问权。
3. 复制[两个店的绑定样例](deploy/chatwoot/bindings.amazon.example.json)至服务端私有配置目录，替换空间、用户、渠道 ID、卖家、市场、邮箱和本店知识库。用 `WEKNORA_CHATWOOT_CONFIG` 指向该文件；同层放坐席个人 `*.token`。凭据不得放在 Git 工作树。详见[部署流程](deploy/chatwoot/README.md#连接已有环境)。
4. `mode: inbox` 不需要 SP-API，支持队列、人工草稿和知识检索。`amazon_review: true` 只给负责人，`manage: true` 才能接手和调整内部状态，`reply` 必须为 false。空间 Viewer 降为只读。相同卖家可绑定多个市场，但不能跨空间。每个地址、每个卖家与市场组合只绑定一次。
5. 在卖家完成[自授权](https://developer-docs.amazon.com/sp-api/docs/self-authorization)或相应的应用授权后，将授权时记录的卖家 ID 与市场写入独立私有文件，如 `trail-us.amazon.json`。按应用类型配置所需角色，勿让浏览器接触密钥。文件权限 `chmod 600 trail-us.amazon.json`。

~~~json
{
  "seller_id": "SELLER_A",
  "marketplace_ids": ["ATVPDKIKX0DER"],
  "client_id": "REPLACE_ON_SERVER",
  "client_secret": "REPLACE_ON_SERVER",
  "refresh_token": "REPLACE_ON_SERVER"
}
~~~

将绑定内 `amazon.mode` 改为 `sp-api`，设置 `amazon.credentials_file` 为该文件名。可选 `include_actions: true` 只读列出平台当前允许的已识别订单动作。服务端检查授权文件与绑定的卖家和市场，再检查返回订单号、销售渠道和市场。**操作员必须确认授权确属该卖家**，JSON 标签本身不证明令牌持有人。支持站点见[固定市场表](internal/amazon/config.go)。

## 接入验收

- 两家店各选一笔已知订单，用真实通知验证收件、线程归属、脱敏、履约和 ASIN。检查消息到达率，不把转发成功当作全部历史同步。
- 同一最近页出现两个不同订单号，或根本没有订单号，应要求人工回卖家平台核实。只有邮件主题或正文中的公开入站候选参与匹配。来信中的号码不构成买家身份凭证。
- 用未授权成员测试另一家店，不能读取会话、知识原文和交接内容。撤销卖家凭据，订单应失败而不是降级为模拟订单。
- 在卖家平台完成一条允许的人工回复，核对平台记录后再改内部状态。若站点不允许邮箱方式，使用对应站点的卖家平台。

[买家消息接入研究](docs/isle/amazon-message-ingestion.md) · [Amazon 官方样例](https://github.com/amzn/selling-partner-api-samples) · [客户端契约测试](internal/amazon/client_test.go) · [客服授权测试](internal/support/amazon_test.go) · [技术设计](docs/isle/SDD-2.1.md)
