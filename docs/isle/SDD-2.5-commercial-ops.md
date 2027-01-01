# 2.5 · 商业客服系统能力补强

更新时间：2027-01-01

## 目标

把澄屿从“多店收件箱 + 知识检索”提升为可操作的客服运营台。优先补齐商业产品中最影响日常效率的能力：动态视图、下一条工作、规则化处理方案、上下文复核和运营指标。

本轮只借鉴公开产品的业务行为，不复制商业代码、品牌、私有接口或受限资料。

## 公开产品拆解

| 产品 | 公开能力 | 澄屿采用方式 |
| --- | --- | --- |
| [Gorgias Views](https://docs.gorgias.com/en-US/manage-views-and-sections-in-gorgias-207768) | 动态视图按条件实时归类；个人视图与共享视图分开 | 保留店铺作用域。个人和同店共享视图只保存枚举条件，不保存客户正文或会话 ID |
| [Gorgias Macros](https://docs.gorgias.com/en-US/macros-101-81846) | 一次点击填入标准回复并执行工单动作 | 加入“工作流方案”：先预览，再确认追加交接待办；不会绕过权限，也不会自动外发 |
| [eDesk Message Rules](https://support.edesk.com/message-rules) | 按市场、语言、商品和订单条件自动打标签或分配 | 先实现只读推荐与下一条工作，不自动转派真实坐席。后续规则引擎必须有版本、模拟运行和审计 |
| [eDesk SLA timers](https://support.edesk.com/edesk-reporting-measure/setting-sla-targets) | 按渠道 SLA 倒计时，按下一次违约时间排序 | 继续使用每店 `response_hours` 与内部倒计时。页面明确它不是 Amazon 平台绩效 |
| [Gladly Routing](https://help.gladly.com/docs/how-routing-works) | 以客户连续会话、任务和技能路由工作；同一会话避免多人重复处理 | 澄屿用“处理下一条”把最早违约、待办和等待时间合并排序；不会在未配置技能时自动抢占会话 |
| [Zendesk SLA policies](https://support.zendesk.com/hc/en-us/articles/5600997516058-About-SLA-policies-and-how-they-work) | SLA 可按优先级、响应/解决指标、业务时间配置 | 先保持可解释的内部计时；下一阶段增加业务时间表与首次响应/解决双指标 |
| [Richpanel Helpdesk](https://www.richpanel.com/helpdesk) | 订单、客户资料、规则、宏、分配和分析集中在坐席界面 | 保持 Amazon 订单只读核对和草稿人工确认；不把未授权订单、买家信息或退款动作塞进工作台 |

## 本轮交付

### 01 工作流方案

- 会话内提供换货、退货、物流、商品、发票五类方案。
- 方案先读取当前交接版本并展示新增、保留、已移除项。
- 只有坐席确认后才追加当前会话的缺失待办。
- 应用后重新加载会话，再由 Copilot 生成草稿；草稿仍走版本复核，不自动发送。
- 失权、版本变化或并发更新时，方案失效，不做部分写入。

### 02 下一条工作

- 队列顶部提供“处理下一条”。
- 排序为：已逾期 → 4 小时内 → 其他有时限 → 无时限；同一层优先有交接待办，再按到期时间和活动时间排序。
- 只进入当前已授权、已加载、仍为 open 的会话。
- 不自动接手、不自动查单、不自动发送。

### 03 复核链路

- 草稿预览包含会话版本、最新来信内容版本、交接序号、引用版本和订单核验时间。
- 填入回复框前服务器再次检查这些版本。
- 编辑器在复核期间发生变化时保留人工文字。
- Amazon 仍是 draft-only；网站会话继续走人工发送与回执台账。

## 下一阶段

1. **规则模拟器**：管理员配置 `if/then` 规则，先在已加载会话上 dry-run，展示命中样本、动作和冲突，再发布版本。
2. **技能路由**：按语言、站点、商品线、时区和坐席技能给出推荐负责人；默认只推荐，不改上游负责人。
3. **业务时间 SLA**：支持工作时间、节假日、首次响应和解决目标；与平台绩效分开显示。
4. **运营报表**：只对有授权且成功加载的会话聚合，提供响应时间、逾期率、待接手、交接债务和知识命中率；不伪造增长率或收入归因。
5. **客户上下文**：按授权范围拼接连续会话、只读订单和政策依据。原始邮箱、完整订单号、私密消息和跨店记录不进入交接记忆。

## 验收

```bash
python3 -B deploy/chatwoot/lab.py verify
python3 -B deploy/chatwoot/lab.py verify-mail
bash deploy/chatwoot/check.sh
(cd frontend && npm test)
python3 -B scripts/isle/build_pages.py --out /tmp/isle-pages
```
