# 开源电商客服系统 · 澄屿 Isle Desk

维护者：[kris](https://github.com/KrisWuli006) · [English](README.en.md) · [在线演示](https://kriswuli006.github.io/ecommerce-helpdesk/) · [快速启动](#快速启动) · [能力展示](#能力展示) · [上游与许可](#上游与许可)

[体验客服运营台](https://kriswuli006.github.io/ecommerce-helpdesk/support-operations/) · [商家委托演示](https://kriswuli006.github.io/ecommerce-helpdesk/amazon-seller-authorization/) · [亚马逊多店客服演示](https://kriswuli006.github.io/ecommerce-helpdesk/amazon-seller-support/) · [双图交接演示](https://kriswuli006.github.io/ecommerce-helpdesk/case-memory/) · [邮箱与订单接入指南](README-Amazon.zh-CN.md) · [商家授权与客服委托](README-Seller-Access.zh-CN.md) · [商业客服能力融合](docs/isle/SDD-2.4-paid-feature-fusion.md) · [商业运营补强 SDD](docs/isle/SDD-2.5-commercial-ops.md)

澄屿是可自托管的多店铺客服工作台。网站聊天和 Amazon 买家邮件共用收件箱入口，客服使用本店知识库（RAG）查证，在换班后恢复待办和政策依据。网站支持人工发送；Amazon 只生成可编辑草稿，由坐席到对应平台确认后回复。

**同样是换货，为什么一家店让顾客付运费，另一家却能免费上门取件？** 澄屿把网站咨询、店铺知识和原文放在同一张工作台里。客服接手会话后，只查当前店铺允许的资料，核对条款，把依据放入草稿，编辑好再发给顾客。

[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](go.mod)
[![Vue](https://img.shields.io/badge/Vue-3-42B883?logo=vuedotjs&logoColor=white)](frontend/package.json)
[![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?logo=docker&logoColor=white)](deploy/chatwoot/compose.yml)
[![License](https://img.shields.io/badge/License-MIT-4058D9)](LICENSE)
[![Pages](https://github.com/KrisWuli006/ecommerce-helpdesk/actions/workflows/pages.yml/badge.svg)](https://github.com/KrisWuli006/ecommerce-helpdesk/actions/workflows/pages.yml)

![澄屿多店铺客服工作台：左侧为店铺和会话，中间为客户消息，右侧高亮换货运费依据](docs/public/showcase/knowledge.png)

<details>
<summary><strong>展开登录页、新对话入口与知识库目录</strong></summary>

![澄屿登录](docs/public/showcase/login.png)

已有知识库可以直接检索原文。个人问答与顾客会话分开，避免把客户对话变成个人聊天历史。

![新对话与常用入口](docs/public/showcase/ask.png)

![两家店铺的独立知识库](docs/public/showcase/library.png)

</details>

## 2.4 · 从排队到回复

[打开客服运营台](https://kriswuli006.github.io/ecommerce-helpdesk/support-operations/) → 点「优先处理的退换」→ 选 Casey → 确认补齐 2 项待办。已核对的签收时间会保留。再点「预览双语草稿 → 模拟政策改版 → 复核并填入」，体验旧草稿被拦下、手写内容不变。演示使用 6 条虚构咨询，刷新后重置。

本机部署版使用实际收件箱。按店铺、负责人、时限、问题和交接状态筛选；可保存个人或同店共享视图。点击负载面板中的数字，直接回到对应的待办。内部倒计时不是平台绩效。

![按店铺查看逾期、临期与待接手的会话，点数字返回队列](docs/public/showcase/store-workload.png)

<details>
<summary><strong>展开处理方案和中英双语草稿实测</strong></summary>

处理方案只追加缺失的核对项，不改已完成的内容。多人同时修改时，旧预览会失效。

![处理方案：保留签收时间等原有记录，只补换货库存](docs/public/showcase/case-playbook.png)

填入前重新检查当前坐席、买家来信、交接版本和引用原文。默认使用规则和本店条款；如需生成模型，需单独为该店[指定模型](deploy/chatwoot/README.md)。版本核对不等于自动审批退款或保证模型结论正确。

![双语草稿引用当前店铺政策，显示三项交接条件，原有草稿不会被直接覆盖](docs/public/showcase/draft-review.png)

</details>

## 商业运营能力补强

这一版加入工作流方案和“处理下一条”：先预览交接待办，再按内部时限进入最需要处理的会话。它不会自动接手、查单、发信或改订单。商业产品对照、规则模拟器、技能路由、业务时间 SLA 与报表计划见 [SDD 2.5](docs/isle/SDD-2.5-commercial-ops.md)。

## 亚马逊多店铺管理与客服交接

美国站和英国站的邮件一起排队，按等待时限排序。进入会话后再查该店订单，队列本身不批量查询订单。示例使用真实邮件处理器和虚构订单；实盘需要卖家授权。

![亚马逊多店铺客服系统：跨站点筛选买家邮件与待处理会话](docs/public/showcase/amazon-queue.png)

商家先在 Amazon 官方页面登录并授权，再回工作台核验店铺和分配坐席。客服不会拿到卖家密码或登录 Cookie。

**买家咨询从哪里来？** 在对应站点的「通知首选项 → 消息 → 买家消息」添加本店专属邮箱。邮件通过 IMAP 或转发进入本店收件箱。授权查单不会同步站内信。打开[收件链路与开源实现](docs/isle/amazon-message-ingestion.md)，或在演示中试试「模拟买家追问」和「重复投递同封邮件」。

![商家授权与客服委托：核验站点后选择负责的坐席](docs/public/showcase/amazon-access.png)

### 换班之后，哪些条件还没核对？

处理图记住未完成的核对项，资产图指向当前店铺、订单核对记录和政策原文。点「继续查证」，系统复核原文版本、排除已失效的条款，再按未完成项检索。

选中政策节点，点击「同店引用」，还能查到自己负责、也引用这条原文的其他会话。版本变更时会标明待复查。离线交互版解压后打开 `index.html`，无需服务器；同店反查使用已部署的工作台。

![双图记忆：换货来信、待办、政策与核对记录](docs/public/showcase/case-process.png)

<details>
<summary><strong>展开资产图、按待办续查与订单核对</strong></summary>

![客服资产图：当前美国站的收件箱、负责人和政策](docs/public/showcase/case-assets.png)

![复核上次政策，并将新检索结果作为候选展示](docs/public/showcase/case-recall.png)

![核对订单后人工编辑 Amazon 草稿](docs/public/showcase/amazon-order.png)

</details>

## 它解决什么问题

售后客服最容易出错的地方，不是找不到一条答案，而是把另一家店的规则当成了这家店的承诺。

| 同一问题：换货时寄回运费谁承担？ | 应该核对的条件 | 示例资料给出的答案 |
| --- | --- | --- |
| 青岚户外 · 防风外套 | 是否在签收 7 天内，仅试穿、未水洗，吊牌和包装完整 | 尺码不合适时买家承担寄回运费，店铺承担换出运费 |
| 栖木家居 · 月白台灯 | 是否为首次换货、未安装未通电、包装配件完整 | 符合条件时可预约指定免费上门取件，店铺承担寄回运费 |

[在线切换两家店看依据](https://kriswuli006.github.io/ecommerce-helpdesk/#try) · [查看示例知识原文](deploy/chatwoot/seed_kb.py) · [下载离线交互版](https://kriswuli006.github.io/ecommerce-helpdesk/isle-desk-demo.zip) · [下载离线截图展示册](https://kriswuli006.github.io/ecommerce-helpdesk/isle-desk-tour.html)

两套政策均为虚构示例。在线演示只在浏览器中运行，不接触真实会话或模型。下方截图来自实际运行的产品。本地安装后，访客与客服可以通过真实网站渠道双向收发消息。

## 核心能力

| 模块 | 工作方式 |
| --- | --- |
| **共享收件箱** | 切换店铺，查看我的、未分配、全部和已解决会话。按等待时长排序，筛选已加载的来信 |
| **亚马逊多店客服** | 按站点、负责人和内部时限筛选。接入授权邮件、可选 SP-API 订单只读核对；不模拟卖家平台发送 |
| **双图记忆** | 刷新后恢复问题和待办，原文版本变化时排除旧内容；不会把一次核对当作永久事实 |
| **有出处的知识检索** | 用客户消息或选中的一句话准备检索词。由客服确认后检索当前店铺，打开原文并定位到对应片段 |
| **快捷回复与草稿** | 行首输入 `/` 找常用语；按店铺短码和当前坐席权限过滤。摘录、常用语都先进入可编辑草稿 |
| **发送与回执** | 发送前重查会话版本和负责人。重复提交返回已有结果，结果不明时先核对，不自动重发 |
| **自有访客端** | 桌面和手机使用同一套网站咨询界面，支持历史消息、继续咨询、已读和结束访问 |
| **权限与私有部署** | 按工作空间、坐席身份、收件箱和知识库限定范围；客服使用应用登录态，渠道的坐席凭据只在后端 |

## 快速启动

适合 **macOS / Linux**。需要 Git、Python 3.11+、[uv](https://docs.astral.sh/uv/)、curl、Node.js 22.16+、Go 1.26+、C 编译器和 Docker Compose v2。先启动 Docker。首次启动会下载依赖、容器和本地中文嵌入模型。示例知识检索和手工回复不需要付费模型 API。

~~~bash
git clone https://github.com/KrisWuli006/ecommerce-helpdesk.git
cd ecommerce-helpdesk
python3 -B deploy/chatwoot/lab.py start
python3 -B deploy/chatwoot/lab.py account
~~~

1. 打开 [客服工作台](http://127.0.0.1:18185/platform/support)，用终端显示的主坐席登录。
2. 在另一个标签页打开 [访客端](http://127.0.0.1:18187/)，问「防风外套只试穿过一次，换小一码的寄回运费谁出？」。
3. 回到青岚店的「未分配」，接手会话。点击「退换运费」→「查看原文」→「插入摘录」，编辑后点击「发送给客户」。回访客页查看回复。
4. 换到栖木家居的会话搜索「换货运费」，比较两店资料。只读坐席只能看到获准的收件箱。
5. 主坐席打开[亚马逊多店](http://127.0.0.1:18185/platform/amazon) → Casey → 核对订单 → 依据知识拟稿 → 复核并填入。也可点「交接记忆 → 继续查证」。勾选一个待办后刷新，再进入可查看保存的状态。

~~~bash
# 检查本机服务和两店示例，不发送消息
python3 -B deploy/chatwoot/lab.py verify

# 13 项收件与追问归并检查，使用模拟传输，事务回滚
python3 -B deploy/chatwoot/lab.py verify-mail

# 停止本项目，保留数据卷、账号和配置
python3 -B deploy/chatwoot/lab.py stop
~~~

> 这套命令建立独立的本机环境，不是面向公网的生产配置。连接已有服务请先看[部署与绑定](deploy/chatwoot/README.md)，不要在已有商家数据库中运行示例初始化脚本。根目录的上游 Compose 文件不是这个演示的启动入口。

## 能力展示

### 01 · 从网站发起咨询

顾客先选择常见问题或直接输入，确认后再发出。回复保留在当前访客的会话中；结束本次访问后，浏览器不再展示这段历史。

![访客收到客服回复](docs/public/showcase/guest.png)

<details>
<summary><strong>展开坐席端同一会话及已读回执</strong></summary>

![坐席发出消息后查看已读状态](docs/public/showcase/chat.png)

渠道接受、送达和已读分开显示。坐席端只展示公开消息，不把内部备注当成客户所见内容。

</details>

### 02 · 查到依据，再写答复

客户问到换货条件时，可以从客户消息准备检索词，先移除无关个人信息再查。选中结果后打开原始文档，在会话旁边核对原句。

![原始文档定位并高亮条款](docs/public/showcase/native.png)

<details>
<summary><strong>展开摘录与应用方式</strong></summary>

![换货条件摘录](docs/public/showcase/excerpt.png)

把选中的文字插在光标位置，不覆盖原有草稿。切换到别的会话时，草稿只保留在当前标签页内存中。

</details>

### 03 · 常用语与键盘操作

回复框行首按 <kbd>/</kbd>，搜索「换货」或短码。按上下键选择，回车只插入，不发送。商品条件和运费由客服核对后决定。

![按店铺权限筛选常用语](docs/public/showcase/quick.png)

<details>
<summary><strong>展开键盘操作与深色工作台</strong></summary>

<kbd>J</kbd> / <kbd>K</kbd> 切换会话，<kbd>R</kbd> 聚焦编辑框，<kbd>B</kbd> 查知识，<kbd>?</kbd> 查看快捷键。输入法组合输入期间不会切换会话。

![快捷键说明](docs/public/showcase/keys.png)

![深色工作台](docs/public/showcase/dark.png)

</details>

### 04 · 手机接待与访客服务

窄屏使用列表和详情两级页面，回复框和知识入口保留在当前会话内。

<p align="center">
  <img src="docs/public/showcase/operator-list.png" width="30%" alt="手机收件箱" />
  <img src="docs/public/showcase/operator-phone.png" width="30%" alt="手机坐席回复" />
  <img src="docs/public/showcase/guest-phone.png" width="30%" alt="手机访客端" />
</p>

<details>
<summary><strong>展开移动端登录页</strong></summary>

<img src="docs/public/showcase/login-phone.png" width="320" alt="移动端登录" />

</details>

## 工程与验证

~~~text
网站访客  →  独立访客服务  →  网站消息渠道  ←  工作台后端  ←  客服坐席
                                        ├── 店铺知识库与原文片段
                                        └── 操作台账与回执核对
~~~

- [服务端适配](internal/support) · [自有访客客户端](internal/portal) · [工作台组件](frontend/src/views/support) · [品牌资源](frontend/product)
- [部署指南](deploy/chatwoot/README.md) · [接入现有服务](deploy/chatwoot/bindings.example.json) · [访客服务协议](deploy/chatwoot/PORTAL.md)
- [验收记录](docs/isle/verification.md) · [工程检查脚本](deploy/chatwoot/check.sh) · [设计决策](deploy/chatwoot/ITERATION-2.md) · [贡献指南](CONTRIBUTING.md)

本次验证使用两个网站收件箱、两个模拟邮件收件箱与五篇示例文档。测试覆盖真实网页收发、访客隔离、跨店拒绝和重复提交。未将网页渠道描述为电商平台原生接入；外部商户、订单退款、聊天生成模型和生产容量需要单独配置及验证。

## Amazon 邮件与 SP-API 的边界

澄屿可以将多个 Amazon 站点的已验证客服邮件接入独立收件箱，按卖家账号、站点、邮箱和工作空间隔离。客服在同一工作台里查看待办、核对本店知识和订单摘要、生成可复制草稿。

Amazon Messaging API v1 主要返回订单可用的消息动作，不是通用买家收件箱读取接口。因此本项目默认采用“邮件收件 + 订单只读核对 + 人工发送”：邮件由 Chatwoot Email 收件箱接收；Orders API 只显示站点、订单尾号、履约状态、数量和 ASIN；最终回复由 Seller Central 或已授权邮箱发出。不会把 Amazon API 误包装成“站内信直接发送”。

[中文接入指南](README-Amazon.zh-CN.md) · [亚马逊多店设计](docs/isle/SDD-2.1.md) · [双图记忆设计](docs/isle/SDD-2.2-dual-graph-memory.md) · [Amazon English guide](README-Amazon.md)

## 上游与许可

澄屿基于 [Tencent/WeKnora](https://github.com/Tencent/WeKnora/tree/cab1b56dcb445d89c31da55ede317320efd8750b) 的工作空间和检索能力开发，通过 API 连接独立的 [Chatwoot Community Edition](https://github.com/chatwoot/chatwoot) 消息服务，本轮验证使用 CE 4.21.0。新增了工作台内的客服会话、自有访客端、店铺范围控制、发送台账和兼容迁移，不包含 Chatwoot 企业目录代码。

保留 [LICENSE](LICENSE)、[第三方声明](THIRD_PARTY_NOTICES.md) 和 [组件版权全文](frontend/product/OPEN-SOURCE-NOTICES.txt)。[上游中文资料](README.upstream.zh-CN.md) 用于查阅底座能力；安装本项目请以上面的快速启动为准。
