# 2.1 · 多店客服与搜索入口设计

时间：2026-12-31。基线 `d106f06`。产品名保留「澄屿 / Isle Desk」。GitHub 项目名使用 `ecommerce-helpdesk`，不把其他渠道误标成 Amazon 独占产品。

## 目标

1. 搜索入口：GitHub 仓库、README、About、Topics 和 Pages 互链。中文、英文首页各有一个固定 URL，另有中英文 Amazon 多店客服指南。每页服务不同搜索意图，可在禁用 JS 时读到核心信息。提供语言对照、自指规范网址、站点地图、可复验的链接与结构化数据检查。展示互动只使用示例，不接实盘。
2. 多店队列：只读汇总已授权 Amazon 收件箱；等待计时、站点、负责人、优先处理、加载范围和失败分店都可见。选择单条后进入原有会话，路由保留绑定 ID，避免两个店显示号相同而串单。队列不拉取任何订单或自动调用外部模型。
3. 分店绑定：一个接收地址只绑定同一工作空间内一个卖家与站点。绑定和实际邮件渠道双重核对，每个卖家独立授权，不由浏览器传卖家、订单号、服务器地址或访问令牌。无绑定则不显示入口，不影响网站收件箱。
4. 协作与发送：通过 Chatwoot Email 收件箱接入已验证的邮件链路。站内信邮件与渠道账户的对应关系必须由管理员预先校验。只有本人已接手且有草稿权限的坐席能编辑和复制；站内信由本人去对应站点 Seller Central 核对后发送，内部解决不等于平台已回复。服务端阻止 Amazon 会话通用回复接口，普通网站原有发送不变。
5. 订单核对：从最近公开来信识别单个订单候选，明确操作后由服务端查询 Orders 2026-01-01；不请求 BUYER、RECIPIENT 或地址。订单和站点不匹配、候选有歧义、权限变化均拒绝。只显示尾号、履约、数量、ASIN 等有限字段。可选读取该笔订单允许的 Messaging v1 动作；不自动发送。示例、仅收件箱和实盘凭据三种模式严格区分。
6. 验收：原站 31 项不回退。补测两家模拟店、两份不同政策、普通渠道与 Amazon 权限隔离、无法直接发信、订单核对、双站点路由、授权/限流/错误隔离、抽屉与手机布局。实盘凭据未提供时只做官方契约适配与隔离测试，不给虚假上线结论。

## 消息接入依据

[买家消息接入研究](amazon-message-ingestion.md)

## 依据

[Amazon 订单模型](https://github.com/amzn/selling-partner-api-models/blob/036245af936731d2e4157d04ad1af93671988b69/models/orders-api-model/orders_2026-01-01.json) · [消息接口](https://developer-docs.amazon.com/sp-api/docs/messaging-api) · [自动化配置模型](https://github.com/amzn/selling-partner-api-models/blob/036245af936731d2e4157d04ad1af93671988b69/models/messaging-api-model/messaging_2026-04-20.json) · [多语言网站](https://developers.google.com/search/docs/specialty/international/localized-versions) · [仓库改名影响](https://docs.github.com/en/repositories/creating-and-managing-repositories/renaming-a-repository)

[美国站买卖家消息帮助](https://sellercentral.amazon.com/help/hub/reference/external/G1701?locale=en-US)提到 24 小时响应期；产品将其作为**可配置的内部提醒**，不据此判断平台绩效、案件状态或是否豁免。上线前按目标站点、权限及实际邮箱通知独立验收。
