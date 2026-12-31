# 2.3 · Amazon 商家授权与客服委托

目标：卖家自己在 Amazon 完成登录和授权，只给指定工作空间的指定坐席开通本店客服。店铺数据的读取与客服分工分开确认，任一步失败均不默认开通。

## 授权路径

1. 运营方按卖家、站点、邮件收件箱配置预期绑定，指定商家在澄屿中的授权人和可选坐席。商家不必把自己的 Seller Central 登录交给坐席。授权人与坐席可以是不同用户；授权人无需持有坐席令牌。
2. 授权人登录自己的工作空间 → 亚马逊多店 → 店铺授权 → 选择店铺 → 前往 Amazon。浏览器只跳向目标区域的 Seller Central。商家在 Amazon 登录并完成二次验证、核对应用角色。
3. 服务端支持官网发起的直接回调和中间登录回调。十分钟一次性状态绑定登录人、空间、卖家、站点、绑定和浏览器。回调先移除敏感 URL，再由已登录的同一授权人完成处理，短时票据不交给前端脚本。
4. 服务端换取 LWA 凭据，并调用 Sellers API 的 marketplaceParticipations。仅显示预期站点的店名、市场、参与状态、币种、语言、最近核验时间与续授权提示，不读取主联系人、地址、税号、收款或支付账户。不得把此 API 误称为完整账号接管。
5. 连接完成后默认无人值守、**没有任何坐席获得访问权限**。商家逐个选择预配置坐席，确认范围后开通客服。收件使用独立、核实过的 Email 渠道；邮件和 SP-API 授权不是同一回事。查单只读，回复仍需在卖家平台或已允许的邮件客户端人工确认。
6. 暂停客服清除本地委托，不删除店铺授权；解除连接清除本地授权密文及未完成流程。卖家另在 Seller Central 的 Manage Your Apps 禁用 Amazon 侧授权。关闭已有外部邮件转发和渠道账号权限是独立步骤。

## 绑定、刷新与删除

- 身份来源是工作空间的当前成员关系和服务端配置中的 `authorizer_user_id`。工作空间 Contributor 以上且 ID 匹配的商家授权人能看到授权列表。工作空间管理员、未列名坐席及 API Key 不能代替此人确认。
- 每个委托作用域包含租户、绑定、渠道实例、账号、收件箱、卖家、市场、邮箱、模式和授权人。每个席位指纹再包含坐席和用户映射、管理及核对权限、知识库、快捷语与消息动作范围。条件改变后，不沿用超出旧范围的许可。只有被选中的席位可见，仍需通过渠道实时授权与本店会话校验。
- SQLite 66 / PostgreSQL 153：`support_merchant_flows` 保存状态摘要、期限和发起人；`support_merchant_grants` 保存绑定专属的密文、状态和席位指纹；`support_merchant_events` 记录事件与席位数量，不含凭据。权限更新和事件在同一事务提交，版本冲突返回 409。
- 独立回调页不载入 SPA 或第三方资源。回调参数放入时长 4 分钟、仅同站点使用的加密 HttpOnly 票据后 303 跳到无参数路径。完成授权时匹配原浏览器、登录人、租户、站点、预期卖家和单次状态。中间回调严格匹配 Amazon 域名和应用路径，再次生成状态。LWA 的授权码在请求前消耗对应流程，失败须重启，不自动重放。前置代理也需停记回调的查询串。
- 由服务端正式应用配置和独立密钥加密保存刷新凭据与站点投影；令牌不写日志或传给 JavaScript。刷新凭据明确失效或不再参与目标站点时，核验会移除当地授权和接待席位。不要把本地暂停解释为撤销平台授权。没有实时接入 Amazon 撤权推送，上游变化以主动核验或令牌刷新结果为准。
- 资料最小化：不调用 Sellers 的 `getAccount`，只请求当前区域站点参与列表；匹配目标市场后丢弃其他条目。平台之外的实际邮件转发、会话归属和订单权限还需分别验证。

## 端点

前缀 `/api/v1/support/amazon`。两个公开 GET 只承接 Amazon 返回，不开放客户数据。其余均要求当前工作空间网页身份。授权按钮使用服务器生成的 URI，不接受自定义跳转。

| 方法 | 相对路径 | 说明 |
| --- | --- | --- |
| GET | /connections | 本人的商家授权页数据，无权时空列表 |
| POST | /connections/:binding/start | 传 `version`，发起授权；模拟店走本地状态机 |
| GET | /oauth/login、/oauth/callback | 中间登录与最终跳转；同一浏览器内完成 |
| POST | /oauth/complete | 空 JSON 对象，由后端检查票据和状态后继续或兑换 |
| POST | /connections/:binding/seats | `version` 和 `seats`，传空列表暂停本店所有委托 |
| POST | /connections/:binding/check | 传 `version`，重新拉取市场参与状态，实盘成功后至少间隔 60 秒 |
| POST | /connections/:binding/disconnect | 传 `version`，作废流程，清除本地凭据与全部席位 |

## 收件与授权分离

只有指定商家身份的连接页返回本店公开通知地址。普通坐席不会看到该路由邮箱。坐席可在多店队列选择单店后做[独立收件验证](amazon-message-ingestion.md)。如果授权人与坐席不是同一个人，授权人看不到邮件或会话内容；普通订单授权也不创建或开启 IMAP。

## 验收

- 角色、空间、收件箱、卖家或站点不符、回调过期、重复使用、第三方域名或配置变化均拒绝。
- 凭据只在后端使用，授权密文与绑定关联，日志不包含登录回调参数和业务正文。授权人与坐席的接口不返回凭据。撤权后不得通过旧会话链接继续获取订单与知识。
- 使用隔离的 LWA / SP-API HTTP 替身和独立模拟店验证；没有真实授权前，不发布商家上线或自动收发承诺。

## 参考

[Website Authorization Workflow](https://developer-docs.amazon/sp-api/docs/website-authorization-workflow) · [Seller Central 区域网址](https://developer-docs.amazon/sp-api/docs/seller-central-urls) · [Sellers API](https://developer-docs.amazon/sp-api/reference/getmarketplaceparticipations) · [撤销授权](https://developer-docs.amazon/sp-api/docs/revoke-authorizations) · [应用续授权](https://developer-docs.amazon/sp-api/docs/reauthorize-applications) · [邮箱与订单接入](../../README-Amazon.zh-CN.md)
