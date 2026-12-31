# Amazon 卖家怎么登录，怎样把客服分给团队？

[商家委托演示](https://kriswuli006.github.io/ecommerce-helpdesk/amazon-seller-authorization/) · [多店收件指南](README-Amazon.zh-CN.md) · [数据和接口设计](docs/isle/SDD-2.3-merchant-consent.md) · [English](README-Seller-Access.md)

**登录权留给商家。** 商家在自己的设备打开澄屿，在 Amazon 官方网站完成登录和二次验证。授权回到工作台后先检查店铺，再勾选负责该店的客服。客服用个人工作台账号接待，不使用卖家主账号。

## 三种身份

| 人员 | 做什么 | 不会自动获得什么 |
| --- | --- | --- |
| 部署管理员 | 预配工作空间、站点、预期卖家、邮箱、知识库和可选坐席 | 不能仅凭管理员身份替商家授予席位 |
| 商家授权人 | 使用自己的澄屿身份发起授权，核对应用和站点，选人、暂停、断开 | 不因商家身份自动读取客服会话 |
| 客服坐席 | 进入已获准的收件箱，按预先设置的角色查看消息、查本店政策、接手、核对订单、整理草稿 | 不获得卖家密码、二次验证码、财务、退款、改订单或主账号控制权 |

## 商家操作

1. 打开部署方提供的 `https://你的工作台域名/platform/amazon/connections`，登录**自己的澄屿账号**。选择需要授权的工作空间和店铺。看不到店铺时，请核对空间成员、预配授权人 ID 和站点，不要把卖家登录信息发给客服。
2. 核对店铺标签、市场和卖家 ID 尾号，点「前往 Amazon 授权」。在 Amazon 页面登录，查看应用实际申请的权限后确认。全程使用同一浏览器，不要把回调网址发给别人。
3. 返回后核对站点、店名、币种、语言。检查不通过不能开通。**连接成功只完成店铺授权，初始坐席为零。**
4. 在「客服委托」勾选坐席，核对每人的范围，点「保存接待权限」。坐席登录工作台 → 亚马逊多店，进入指定店铺。外部邮件另行接入，没接邮箱不会凭空出现站内信。
5. 交班时用「交接记忆」记录待核对条件与政策来源。坐席只能复制草稿。若由服务商在 Seller Central 内操作，商家还需根据目标站点的[用户与合作方权限](https://sellercentral.amazon.com/gp/help/external/901?language=en-US)单独授予相应权限；SP-API 同意页不会产生后台登录席位。
6. 停止合作：先点「暂停接待」或「解除连接」。前者保留店铺授权；后者清除本地连接凭据和席位。**Amazon 侧仍需由卖家进入 Manage Your Apps，找到应用并 Disable authorization**，另关邮箱转发、独立的渠道/后台访问和人员权限。见 [Amazon 撤销授权](https://developer-docs.amazon/sp-api/docs/revoke-authorizations)。

## 本机先试

按[快速启动](README.md#快速启动)运行独立实验环境，用主坐席打开[本机店铺授权](http://127.0.0.1:18185/platform/amazon/connections)。演示中主账号兼任两家虚构店的授权人和测试坐席，便于单人验收。真实运营请拆为独立身份。

试一次「英国站 → 暂停接待」，回到多店队列只剩美国站。再选「英国站 → 解除连接 → 连接模拟店铺」，此时仍然不能接待。勾选林一然并保存，再到队列看到英国站。两店恢复后运行 `python3 -B deploy/chatwoot/lab.py verify`。示例重启不会擅自恢复已暂停的接待权限。

## 生产部署清单

1. 为其他卖家提供服务时使用可供其授权的 SP-API 应用。自用私有应用的自授权不等于面向第三方商家的授权。先按 Amazon 的[应用授权说明](https://developer-docs.amazon/sp-api/docs/authorizing-selling-partner-api-applications)完成应用登记、所需角色和上线流程。通过[官网授权流程](https://developer-docs.amazon/sp-api/docs/website-authorization-workflow)配置**同一 HTTPS 站点**：

   | 设置 | 例子 |
   | --- | --- |
   | 商家入口 | `https://desk.example.org/platform/amazon/connections` |
   | OAuth Login URI | `https://desk.example.org/api/v1/support/amazon/oauth/login` |
   | OAuth Redirect URI | `https://desk.example.org/api/v1/support/amazon/oauth/callback` |

   直接返回流程使用注册的默认回调；若注册多个地址，请让本服务使用上面的准确默认地址。当前实现从工作台发起，不是未登录的 Appstore 自助入驻。

2. 用专用工作空间隔离不同商家。将[绑定示例](deploy/chatwoot/bindings.amazon-oauth.example.json)复制到源码目录以外。逐项替换 `tenant_id`、`authorizer_user_id`、`seller_id`、`marketplace_id`、`mailbox`、渠道账号、知识库、坐席 ID 与令牌文件。授权人须是这个空间的有效 Contributor 或更高角色，成员授权由工作台管理员核对。授权人可以不在 `members` 里。`display_name` 是授权人看到的坐席标签，请使用可区分的名称。
3. 每个卖家 × 市场使用独立的已验证邮件收件箱。`mode: oauth` 不填写 `credentials_file`；`reply: false` 固定禁止通用发送。服务端配置是坐席权限的上限；勾选不是提升权限。授权与席位仅约束澄屿，不能替代知识库、邮件服务、Chatwoot 自身和 Seller Central 的权限管理。
4. 在服务端私有文件（例 `/etc/isle/isle-amazon-oauth.json`，权限 0600）填写应用信息。不要放到代码库、浏览器或聊天里。`public_origin` 只包含 HTTPS 的协议和主机，不带路径或尾斜杠。

~~~json
{
  "application_id": "amzn1.sellerapps.app.REPLACE-WITH-APP-ID",
  "client_id": "REPLACE_WITH_LWA_CLIENT_ID",
  "client_secret": "REPLACE_ON_SERVER",
  "public_origin": "https://desk.example.org",
  "draft": true
}
~~~

5. 配置服务端运行环境。`ISLE_AMAZON_GRANT_KEY` 是独立的 32 字节随机密钥，标准 Base64 编码，从密钥管理服务注入。保持各实例一致；不要每次启动都生成新值。以下是首次单机初始化示例，`noclobber` 防止覆盖旧密钥。

~~~bash
export WEKNORA_CHATWOOT_CONFIG=/etc/isle/bindings.json
export ISLE_AMAZON_OAUTH_CONFIG=/etc/isle/isle-amazon-oauth.json
(umask 077; set -C; openssl rand -base64 32 > /etc/isle/isle-amazon-grant.key)
export ISLE_AMAZON_GRANT_KEY="$(cat /etc/isle/isle-amazon-grant.key)"
~~~

   生产请用受管密钥存储并保留受控恢复方案。数据库迁移至 SQLite 66 或 PostgreSQL 153 后启动标准应用。`lab.py` 只用于本地模拟，不能用来运行真实店铺授权。正式发布的应用将 `draft` 设为 false。
6. 反向代理保留原始 Host，工作台与回调同源，HTTPS 全程开启。两个回调只允许 GET，不应将回调查询串、Cookie、请求头或正文写入反向代理日志、缓存、APM 或错误页面。不要用 GitHub Pages 当 OAuth 回调。工作台会在前端载入前把返回参数换成短时加密的 HttpOnly 票据，并由原登录人完成验证。
7. 上线验收：让一个商家核对授权页、一个预配坐席处理一封测试邮件、一个未勾选坐席验证拒绝。再分别检查真实订单、邮箱去重、手动回复、暂停与撤销。订单或消息权限未开通时，不把测试订单当作真实数据。

## 常见问题

- **在 Amazon 已同意，但网页提示失败？** 查看预期卖家、站点参与状态、应用角色、回调登记和 HTTPS 来源。授权流程限制 10 分钟，返回后要及时完成兑换。授权中途切换工作空间或浏览器会失效。
- **店铺已显示，收件箱为空？** 核对已勾选坐席、实际邮件渠道访问权、邮箱路由和成员状态。Sellers API 不是收信接口。
- **能否登录后直接查看卖家的全部资料？** 当前只展示参与站点的必要信息。未调用含企业地址、主联系人等信息的完整账户接口。核对订单与回复权限独立。
- **如何处理授权失效？** 页面显示最近成功核验时间和续授权提醒。可主动重新核验；本版本没有实时撤权事件订阅。外部变化以核验或刷新结果为准。高风险离职或终止合作请先在本工作台立即暂停。

[客户端实现](internal/amazon/authorization.go) · [委托变更和审计](internal/support/merchant.go) · [隔离回调](internal/support/merchant_oauth.go) · [流程测试](internal/support/merchant_test.go)
