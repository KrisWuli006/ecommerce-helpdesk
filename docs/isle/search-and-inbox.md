# 电商客服系统：搜索入口与多店方案选型

2026-12-31 · [项目首页](../../README.md) · [中文演示](https://kriswuli006.github.io/ecommerce-helpdesk/) · [English](https://kriswuli006.github.io/ecommerce-helpdesk/en/)

## 为什么保留澄屿，把仓库改为 ecommerce-helpdesk

「澄屿 / Isle Desk」是产品名。首次接触项目的运营人员更常从问题出发：多家店的买家消息在哪看？两家店的运费规则不一样，交接时怎么防止答错？本项目用商品售后场景展示功能，仓库名用描述产品类别的 `ecommerce-helpdesk`，不限制为单个渠道。

用 GitHub 仓库搜索抽样，记录当时的匹配数量。以下是可复查的**仓库数**，不是 Google 搜索量、难度、曝光或流量预测；匹配数会随仓库变动。

| 查询语句 | 当次匹配 |
| --- | ---: |
| `"ecommerce helpdesk" in:name,description,readme` | 38 |
| `"amazon seller" "helpdesk" in:name,description,readme` | 48 |
| `"shared inbox" in:name,description` | 343 |
| `"电商客服" in:name,description` | 345 |
| `"亚马逊" "站内信" in:name,description,readme` | 17 |

通过 Google 检索 `Amazon seller helpdesk multiple stores buyer seller messaging email shared inbox software` 和 `亚马逊 多店铺 站内信 管理 客服 软件 邮箱`，参考 [ReplyDesk](https://www.replydesk.com/apps/helpdesk-for-amazon)、[eDesk](https://www.edesk.com/blog/omnichannel-communication-software-ecommerce/) 和[领星售后邮件](https://www.lingxing.com/help/article/Aftersalesmail)。这些是产品展示和操作流程参考，不作为接口能力或独立效果证明。

## GitHub 项目对照

| 项目 | 借鉴点 | 本项目选择 |
| --- | --- | --- |
| [FreeScout](https://github.com/freescout-help-desk/freescout) | 以邮箱和团队分工组织客服 | 独立店铺收件箱，统一已授权待办 |
| [UVdesk](https://github.com/uvdesk/community-skeleton) | 支持工单和知识协作的自部署产品形态 | 尽量保留单一会话详情，不为每个邮箱另开后台 |
| [Chatwoot](https://github.com/chatwoot/chatwoot) | 邮件、公开消息和坐席协作 | 使用独立 CE 渠道服务，站内信不伪装为原生网站会话 |
| [WeKnora](https://github.com/Tencent/WeKnora) | 文档、知识检索和原文定位 | 同一工作空间内再按店铺限制可检索知识库 |
| [Amazon SP-API samples](https://github.com/amzn/selling-partner-api-samples) 和 [models](https://github.com/amzn/selling-partner-api-models) | 卖家授权、订单字段和接口边界 | 收件走已核实的邮箱；核对订单才使用只读接口，发送由人操作 |

## 搜索落点与复核

| 入口 | 要解决的问题 | 页面可操作内容 |
| --- | --- | --- |
| [中文首页](https://kriswuli006.github.io/ecommerce-helpdesk/) / [English](https://kriswuli006.github.io/ecommerce-helpdesk/en/) | 开源电商客服系统、self-hosted ecommerce helpdesk | 对比两店政策、编辑草稿、预览访客消息与部署命令 |
| [亚马逊多店](https://kriswuli006.github.io/ecommerce-helpdesk/amazon-seller-support/) / [Amazon seller helpdesk](https://kriswuli006.github.io/ecommerce-helpdesk/en/amazon-seller-support/) | 多店铺来信、授权收件箱、SP-API 查单 | 在 US / UK 切换，验证订单和草稿没有串店 |
| [交接记忆](https://kriswuli006.github.io/ecommerce-helpdesk/case-memory/) / [Agent handoff](https://kriswuli006.github.io/ecommerce-helpdesk/en/case-memory/) | 客服 AI 怎么恢复待办与政策依据 | 勾选、模拟新来信和改版、切图、恢复交接 |

每个 URL 有独立的静态正文、标题、描述、语言标记、可抓取链接、canonical、hreflang、Open Graph、JSON-LD。三组页面共同列在[站点地图](https://kriswuli006.github.io/ecommerce-helpdesk/sitemap.xml)。参见 Google 的[多语言页面](https://developers.google.com/search/docs/specialty/international/localized-versions)、[标题](https://developers.google.com/search/docs/appearance/title-link)与[站点地图指南](https://developers.google.com/search/docs/crawling-indexing/sitemaps/build-sitemap)。

上线后可在已验证的 Search Console 站点提交 sitemap，比较第 7、14、28 天按查询和落地页拆分的曝光、点击与点击率。GitHub Insights 单独记录访客和克隆，不把克隆数折算成 Google 点击。零数据不推算增长率。[GitHub 改名说明](https://docs.github.com/en/repositories/creating-and-managing-repositories/renaming-a-repository)指出项目网站不在仓库自动跳转范围；外部旧 Pages 链接需要手工更新，且不要复用旧仓库名。

~~~sh
node --check presentation/site.js
node --check presentation/guide.js
python3 -B scripts/isle/build_pages.py
# 输出到全新的空目录，供本地或 CI 检查
python3 -B scripts/isle/build_pages.py --out _site
~~~
