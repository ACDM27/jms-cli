# 安全政策

## 私下报告

通过 [GitHub 私密漏洞报告](https://github.com/ACDM27/jms-cli/security/advisories/new) 联系维护者。请勿在公开 Issue、讨论区或拉取请求中披露尚未修复的问题。

请提供受影响版本、操作系统、预期与实际行为、影响范围和使用虚构数据的最小复现。请移除真实主机、个人信息、令牌、登录二维码、审批单、SSH 密钥和企业配置。发现凭据泄露时，请立即联系所属组织撤销或轮换，再提交脱敏报告。仅在获授权的测试环境中验证。

维护者通过私密报告沟通复现、修复与披露安排。当前优先维护最新 3.2 预发布版。旧版用户请升级。

## 验证下载

从 v3.2.0-rc2 开始，GitHub Actions 为五个 ZIP 和 SHA256SUMS.txt 生成 Sigstore 构建证明。使用最新 GitHub CLI，下载对应 ZIP 和 provenance.json 后，在同一目录执行以下命令。其他平台请替换文件名。

```sh
gh attestation verify jms-3.2.0-rc2-windows-amd64.zip --repo ACDM27/jms-cli --bundle provenance.json --signer-workflow ACDM27/jms-cli/.github/workflows/release.yml --source-ref refs/tags/v3.2.0-rc2 --deny-self-hosted-runners
```

验签失败请停止安装。证明关联构建来源和文件摘要，不代替代码审查、Windows Authenticode、Apple 公证或企业策略签名。安装脚本本身应从可信版本取得并检查。旧版本没有这些证明。

## 企业部署

公开下载不授予任何服务器访问权。使用独立策略签名身份、受限账号与服务端命令控制。禁止提交真实配置、凭据或生产日志。
