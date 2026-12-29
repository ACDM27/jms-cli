# 3.3 企业接入

## 使用者

在配置好飞书 CLI 的交互终端运行 `jms onboard --site https://enroll.example.org`，将地址替换为经管理员确认的企业站点。不要从聊天或网页复制未经确认的站点。使用本机分发时直接运行 `jms onboard`。只扫描本人发起的二维码。已有飞书会话可加 `--reuse`，始终在线核对企业、应用与个人身份。

首次在 Windows 上可追加 `--windows` 使用当前用户 DPAPI。相同系统账号中的程序也可能解密。其他情况设置独立口令。已有配置不得跨账号使用。新密钥在本机生成，首次导入时核对屏幕中的 API 域名、用户名与指纹，只在本机输入本人短期 JumpServer Bearer 令牌，勿使用管理员凭证。飞书授权不能直接用于写 JumpServer。

已绑定设备直接以 SSH 公钥登录并刷新授权。已有未绑定密钥可追加 `--bind`，仅当 SSH 返回认证失败时进入导入。程序不会删除或覆盖远端密钥。若网络中断，先核查个人中心，再决定是否重试。未提供个人接口时可使用 `jms pubkey` 手动绑定。失败后保留生成的密钥，不要重新初始化。

接入成功后运行 `jms doctor`、`jms auth whoami`、`jms asset list`。清单实时获取，不提供离线权限。成功接入后自动开启只读巡检，不增加服务器权限。主动 lock 后需本人重新 auth login。账号可见资产与签名目标按地址求交集，最终连接仍需网关授权。

## 管理员

1. 先按 [管理员手册](ADMIN.md) 建立身份映射、专用账号和权限。接入不会为新员工创建 JumpServer 用户或分配主机。沿用 jms-3.1 策略格式和到期时间，保持 Approval 为空。签发审核须涵盖网关、API 地址和用户权限。
2. 在隔离的 Windows 试点签发机准备 Go、Python cryptography、与 release.pub 对应的签发身份、已签名的个人 enterprise.json 与 .sig、经独立核验的一行 `[host]:port key-type key-data` 格式 known_hosts。使用全新输出目录，禁止提交产物。

```powershell
python tools/enroll.py enterprise.json known_hosts out --source https://enroll.example.org --api https://jump.example.org
```

3. 由受管内网 HTTPS 服务提供 `/v1/bootstrap.json`、`/v1/bootstrap.json.sig` 和 `/v1/profiles/<Subject>.bundle`。同一站点的设备需统一飞书 CLI 绝对路径、摘要和引导有效期。远程模式拒绝重定向、非 HTTPS 和跨源引导。接入客户端不会向配置站点发送飞书令牌。**摘要不是访问凭据**，必须在外层按设备或企业网络隔离并限制用户读取范围，禁用目录列表，保护请求日志。签名只提供完整性，文件未加密。未提供公网托管服务。
4. 本机试点省略 --source，将输出的三个文件仅分发给对应用户，存放于其 ~/.jms-cli。未配置 --api 时只验证已绑定的密钥。客户端仅在本人验证与同步成功后原子替换 enrolled.json，保留旧版文件。撤权需同时在堡垒机实施，离线签名包在到期前仍可能被重放。
5. 接口使用 [JumpServer 本人 SSH 密钥视图](https://github.com/jumpserver/jumpserver/blob/dev/apps/authentication/api/ssh_key.py) 与[导入格式](https://github.com/jumpserver/jumpserver/blob/dev/apps/authentication/serializers/ssh_key.py)。请在目标版本验证个人 Bearer 认证、GET /api/v1/users/profile/ 和 POST /api/v1/authentication/ssh-key/ 兼容性。个人令牌仅用于当前进程，必须使用受信任的企业 API。不要向应用授予全员密钥管理权限。

## 验收与回退

检查身份不匹配、无效签名、过期、无效主机公钥、拒绝导入和锁定状态。接入事件写入本地审计。仅在关闭会话后回退到受控的上一版本，恢复对应版本经审核的签名配置。不要通过删除主机公钥校验解决接入错误。
