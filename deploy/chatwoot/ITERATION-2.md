# 澄屿 · 服务工作台 — SDD 0.2

更新 2026-12-31。基线 `eb43ccd`，新分支 `feature/chengyu-desk`。本轮以网站收件箱为入口，不做订单系统，不更换现有用户与店铺数据。

## 产品决策

1. **同一个产品**：登录、浏览器标题和图标、侧栏、知识、客服与访客入口共用一份品牌配置与标识。身份字段、用户内容、接口、供应商名称和协议不改名。不改版权和开源条款；将来源、许可证和开源组件列入「关于」。不是靠遮挡第三方挂件或修改企业功能开关实现换肤。
2. **坐席操作**：减少重复点击。应能用键盘选会话，在回复处搜索有权限的常用语、核对依据、返回原草稿；随时知道当前店铺、当前顾客、会话状态和同步状态。只读权限不出现可写假按钮。单击发送仍是唯一外发动作。输入法上屏不触发操作。
3. **访客端**：为现有网站收件箱实现独立的文字咨询客户端。Go 仅连接同一已配置的网站服务，不使用坐席凭据。只转发客户端所需的公开文本和回执，拒绝任意上游 URL、指定其他顾客或会话的参数。历史、已读、异常恢复和窄屏都要实测。
4. **工程**：跟进上游稳定修复，验证登录与空间隔离，拆开面板、草稿和输入逻辑，消除新模块造成的样式守卫失败，给有副作用的操作加回归测试。不能以调高守卫阈值来通过检查。

## GitHub 核对及采用方式

- [Tencent/WeKnora 当前合入点](https://github.com/Tencent/WeKnora/commit/cab1b56dcb445d89c31da55ede317320efd8750b)：从 `b93d9e9` 起合入 10 个提交，包含 [资源授权](https://github.com/Tencent/WeKnora/pull/7367)、[部署模式](https://github.com/Tencent/WeKnora/pull/7406)、[空检索词处理](https://github.com/Tencent/WeKnora/pull/6662) 和文档预览依赖更新。上游新增的 SQLite 62 / PostgreSQL 149 恰与旧客服台账版本冲突，后续迁移必须兼容两条升级路径。
- [Chatwoot 发布说明](https://github.com/chatwoot/chatwoot/releases)、[坐席可见常用语](https://github.com/chatwoot/chatwoot/blob/develop/app/controllers/api/v1/accounts/canned_responses_controller.rb)、[键盘修复](https://github.com/chatwoot/chatwoot/pull/15271)：借鉴搜索、预览、插入，以及输入法与 AltGr 保护。账号级常用语与店铺知识权限不同，须显式限定可用范围。运行镜像仍锁定已验证的 CE 4.21.0，不直接部署开发分支。
- [访客消息](https://github.com/chatwoot/chatwoot/blob/develop/app/controllers/api/v1/widget/messages_controller.rb) 和 [会话已读](https://github.com/chatwoot/chatwoot/blob/develop/app/controllers/api/v1/widget/conversations_controller.rb)：按运行镜像核实请求与响应，访客自行发起会话。组件接口并非长期稳定承诺，升级镜像要重跑端到端测试。
- [腾讯 TDesign Vue Next](https://github.com/Tencent/tdesign-vue-next)、[Ant Design 的设计规范](https://github.com/ant-design/ant-design/blob/master/DESIGN.md)：共用颜色、文字、间距、圆角与动效令牌，状态改变在触发的位置反馈。保留 Vue/TDesign 运行栈，不为样式引入第二套全量组件库。
- [WeKnora 许可](https://github.com/Tencent/WeKnora/blob/main/LICENSE) 与 [Chatwoot 许可](https://github.com/chatwoot/chatwoot/blob/develop/LICENSE)：保留原始文件、适用的第三方声明和来源说明。本工程不复制企业目录实现。

## 验收约束

- 新旧两条数据库升级路径都可保留台账和任务签名配置；全新启动不需要手工改表。
- 常规工作路径下登录、导航、收件箱、消息、常用语、知识引用和访客站不出现上游营销入口；专门的「关于」页可查看真实来源。系统管理中的真实供应商、技术兼容字段及开源信息不伪装。
- 访客在自己的页面提问，坐席从原生工作台接手；引用或常用语先写草稿。访客刷新仍看到原消息，只有查看时才产生已读。跨访客隔离，不能错投、私密泄漏或自动重放。
- 复用 22 项只读验收，补做双店常用语、会话版本、未知结果、窄屏、键盘操作及登录返回路径测试。检查运行状态、代码提交、完整源码包、相对前一版补丁与回退说明。
