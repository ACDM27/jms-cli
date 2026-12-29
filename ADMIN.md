# 3.1 企业试点 · 管理员手册

本机策略代理只服务一个飞书主体。跨人员试用必须重新做身份核验、策略签发、网关授权和目标主机隔离。不能将本人的配置或密钥复制给其他人。当前版本不是公共多租户托管服务。

## 入组

1. 在受管设备上使用飞书官方 lark-cli 完成应用注册。使用可信的原生二进制绝对路径，不填写 PowerShell 包装脚本。核对 tenant_key、union_id、open_id 与 JumpServer 已绑定的飞书用户。禁止只按显示名匹配。Subject 是 UTF-8 字符串 tenant_key|union_id|open_id 的 SHA-256 小写十六进制摘要。签名策略的 LarkHash 为 lark-cli 可执行文件的 SHA-256 小写摘要。
2. 为用户配置独立的 jmsai_ 前缀 Linux 账号，无 sudo、无口令登录、无可写家目录。只在批准的主机安装受限 shell。server/jms-read 是 30 号机实例，包含该环境专属堡垒机来源和系统命令路径，移植时须先核对。脚本与 authorized_keys 归 root 所有，账号不可修改。限制来源，仅允许强制命令 jms-read，关闭 PTY、所有转发及用户初始化脚本。仅将独立私钥存入 JumpServer 托管账号，不能交给业务使用者。生产环境应采用隔离的专用堡垒机身份，避免复用已有 root 权限的用户。
3. 检查资产和上级节点是否有通配授权。JumpServer 仅授权指定用户、单资产、专用账号、SSH 连接动作，不启用 SFTP。账号、堡垒机授权及签名策略设置一致的到期日，验证实际值。
4. 参考 policy.example.json，在受控签发机填入个人策略。Read 必须与主机命令目录取交集。Approval 保持空对象。由可信签发环境对 enterprise.json 原始字节生成 Ed25519 签名。当前试点与发行共用公钥，正式推广前应拆分策略和发版权限，将签名密钥迁至独立签名环境。仅下发 enterprise.json 及 enterprise.json.sig 到本人 .jms-cli 目录，不下发签名私钥。
5. 通过 auth login、auth whoami、asset list 验证身份。解锁时先同步权限。执行 id -un，必须是受限账号。核对拒绝、锁定、审计、过期和撤权。若客户端版本更新影响 LarkHash，请核实来源后重新签发整份策略，勿跳过校验。

## 审批和审计

试点未启用真实工单。Approval 预留 Definition、Widget、Approvers、Services 字段，分别对应专用流程定义、唯一单行文本控件、独立审批人 open_id 列表和资产别名到单个服务名的映射。适配器按飞书原生流程发起和读取实例，见[飞书审批实例概述](https://open.feishu.cn/document/server-docs/approval-v4/instance/overview-approval-instance)。正式启用前需验证应用范围、实例字段和独立审批链，采用受控后端实施身份检查、请求去重和原子执行。不要把现有服务器分配流程填进运维变更策略。现有受限 shell 必须保留，试点无法执行重启。

审计数据分为三处。本机 audit-31.jsonl 记录身份校验及会话操作结果，JumpServer 记录实际连接与命令，Linux 系统日志标识为 jms-enterprise。用命令末尾的 JMS_OK_ 请求编号关联。未送达服务器的拒绝只在本机。日志集中存储、独立保留策略和高可用审批执行器不在本次试点中。

## 退出试点

先 lock 并在堡垒机禁用专用授权、停止现有专用会话，再停用专用资产账号和受限主机账号，保留必要审计。若仅回退客户端，先确认旧客户端权限更宽，不能将回退作为解除安全限制的方式。不要在专用账号仍存在时恢复通配授权。
