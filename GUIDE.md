# JMS 3.1.0-rc1 · 企业权限试点

本版本仅适用于预先获授权、管理员已完成注册的内部设备。固定连接本单位 JumpServer 的 SSH 入口。保留个人公钥认证，在每次解锁和执行前在线核验飞书身份。扫码不能代替堡垒机个人密钥，CLI 不接收飞书密码。

## 从源码部署

仓库使用示例地址，默认无法连接真实环境。构建前请将 ssh.go 的 192.0.2.10 换为堡垒机地址，在 known_hosts 填入经独立核验的单条 SSH 主机公钥，将 server/jms-read 的 192.0.2.11 换为目标机看到的堡垒机来源地址。独立发行时请替换 release.pub 并妥善保管对应私钥。参考 [管理员指南](ADMIN.md)。

## 个人使用

Windows 在解压目录的 PowerShell 中运行。macOS、Linux 将 .\jms.exe 替换为 ./jms。使用已配置的飞书官方 lark-cli 和签名策略。管理员应核对应用、租户和身份后再启用。禁止把个人策略或私钥放进发行包。

    .\jms.exe doctor
    .\jms.exe auth login
    .\jms.exe auth whoami
    .\jms.exe asset list
    .\jms.exe actions
    .\jms.exe unlock lab 10

auth login 使用飞书设备授权的基础资料范围。Windows 打开本地二维码，其他系统在终端显示图片路径。只扫描本人发起的授权，核对飞书应用。二维码有效期最多 10 分钟。成功或失败退出时删除临时二维码。已有有效登录可直接使用 whoami。lock 不会退出独立的飞书客户端登录。飞书会话失效或 CLI 更新后，应重新核验登录或由管理员重新签发策略。

保持解锁窗口打开，在另一个终端或授权的 AI 端执行只读巡检。

    .\jms.exe status
    .\jms.exe run lab "id -un"
    .\jms.exe run lab "df -h /"
    '{"target":"lab","command":"hostname","timeout":60}' | .\jms.exe run
    .\jms.exe audit
    .\jms.exe lock

示例别名 lab 由策略指定。授权时间为用户请求时长、30 分钟上限和策略剩余时间的最小值。资产列表使用 Koko 主机菜单的中文或英文列，不做离线回退。若飞书或堡垒机不可用，不自动降级。每次命令均由堡垒机重新鉴权。当前企业版不提供自由 shell、apply、修改目标别名或指定其他资产账号。

## 高风险操作

当前试点没有启用任何高风险操作。以下是审批接口形式，仅供管理员了解。未配置正式流程时，申请和执行都在本机拒绝，不会向飞书发送工单。

    jms risk request ALIAS UNIT
    jms risk execute ALIAS INSTANCE_CODE

审批适配器仅支持策略指定的单个 systemd 服务重启。申请与执行分离，不自动运行，MCP 不暴露这两个接口。未来启用需另行部署独立的受控执行服务、专用原生飞书审批定义、独立审批人和受控的应用身份。当前受限 Linux 账号没有 sudo，服务器强制命令拒绝所有重启，即使有审批也不能执行。不要为此给只读账号开放 sudo。

审核状态、审批人、申请人、审批定义、实例编号、完整表单、目标、服务、随机标识、15 分钟时限及本地一次性记录均须通过。适配器测试使用合成工单；未验证真实飞书审批模板或真实变更。跨机器原子消费应在正式服务端实现。若结果不确定，须人工核查，不自动重试。

## 审计与边界

audit 输出本机最近 40 条事件。每个进入操作处理的请求包含来源标签、目标、资产账号、请求编号、命令名或拒绝摘要、状态、退出码与时长，不记录命令输出和口令。开始事件写入失败时操作停止。实际执行的合法只读命令在 Linux 主机的 jms-enterprise 日志中记录 JMS_OK_ 加请求编号，可与 JumpServer SSH 命令会话和本机事件对照。未解锁或格式不正确等到达会话前的错误不一定记录。本机日志和 cli/mcp 标签不能替代独立的防篡改审计。

AI 仅应通过受控的 MCP 工具调用。若 AI 能任意控制当前桌面账号，它可能直接使用其他客户端、已存在的 root 授权或者 Windows DPAPI。企业版不会注销用户原有的其他通路。生产环境应隔离 AI 操作系统身份、个人运维身份和签名主机。

## 安装

新用户先运行 init USER 设置有口令的个人密钥，或在 Windows 选择 init USER --windows。将 pubkey 输出的公钥绑定至本人 JumpServer。由管理员下发签名策略和受限服务器账号后使用。2.0 与 3.0 已加密个人密钥可以直接复用，先锁定旧版会话。

    codex mcp add jms -- "C:\Tools\JMS\jms.exe" mcp serve

把 skills/jms-ops 安装到用户的 ~/.codex/skills。其他支持 stdio 的宿主传入程序绝对路径和参数 mcp、serve。完成后打开新的 AI 会话。
