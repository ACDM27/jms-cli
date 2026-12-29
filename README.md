# JMS CLI

[![Build and release](https://github.com/ACDM27/jms-cli/actions/workflows/release.yml/badge.svg?branch=main)](https://github.com/ACDM27/jms-cli/actions/workflows/release.yml)
[![预发布](https://img.shields.io/badge/preview-v3.1.0--rc1-orange)](https://github.com/ACDM27/jms-cli/releases/tag/v3.1.0-rc1)
![平台](https://img.shields.io/badge/Windows%20%7C%20macOS%20%7C%20Linux-2563eb)

通过 JumpServer 为运维人员和 AI 助手提供只读巡检。你选择资产和授权时长，AI 在会话内查询负载、磁盘和内存。用完随时锁定。

[安装](#安装) · [首次连接](#首次连接) · [接入-ai](#接入-ai) · [命令速查](#命令速查) · [管理员指南](ADMIN.md) · [版本下载](https://github.com/ACDM27/jms-cli/releases)

> [!IMPORTANT]
> **当前为企业试点版。** GitHub 通用包内置示例网关和空的主机公钥模板，可验证安装、查看版本和命令。连接真实服务器需要管理员提供针对本单位构建的客户端、签名策略和 JumpServer 授权。已有企业版用户请勿用通用包覆盖工作客户端。

## 安装

私有仓库仅对有读取权限的成员开放。准备 [GitHub CLI](https://cli.github.com/) 和 Python 3.9+，首次使用先运行 `gh auth login`。已登录的用户复制对应的一行即可。可先查看[安装脚本](install.py)。

**Windows x64 · PowerShell**

```powershell
gh api -H "Accept: application/vnd.github.raw+json" "repos/ACDM27/jms-cli/contents/install.py?ref=v3.1.0-rc1" | python -I -
```

**macOS / Linux · Intel、AMD 64 位或 ARM64**

```bash
gh api -H 'Accept: application/vnd.github.raw+json' 'repos/ACDM27/jms-cli/contents/install.py?ref=v3.1.0-rc1' | python3 -I -
```

脚本按系统架构下载 ZIP，核对 SHA-256 和程序版本，再替换用户目录中的同名程序。无需管理员权限，不修改 SSH 密钥、策略或 PATH。自动构建包未做平台签名或企业签名，摘要和包来自同一 GitHub Release。

| 环境 | 验证安装 | 当前终端启用短命令 |
| --- | --- | --- |
| PowerShell | `& "$HOME\.local\bin\jms.exe" version` | `$env:Path = "$HOME\.local\bin;$env:Path"` |
| bash / zsh | `~/.local/bin/jms version` | `export PATH="$HOME/.local/bin:$PATH"` |

预期输出为 `3.1.0-rc1`。也可以在[下载页](https://github.com/ACDM27/jms-cli/releases/tag/v3.1.0-rc1)手动下载对应 ZIP 和 `SHA256SUMS.txt`，核验后解压。ZIP 包含可选的 Codex Skill，脚本仅安装 CLI。

## 首次连接

以下命令使用**管理员下发的企业构建**。请先按组织要求配置[飞书官方 CLI](https://github.com/larksuite/cli)，确认 `jms` 指向正确的程序。示例中的 `alice` 和 `lab` 分别换成本人的堡垒机用户名和策略中的资产别名。

1. 运行 `jms doctor` 校验网关。新用户运行 `jms init alice` 设置私钥口令，Windows 也可选 `jms init alice --windows`。已有密钥的用户跳过初始化。
2. 运行 `jms pubkey`，只将公钥绑定到本人的 JumpServer 账号。向管理员领取签名策略。
3. 扫码核验本人身份，查看资产并解锁 10 分钟。保持此终端打开。

```sh
jms auth login
jms auth whoami
jms asset list
jms unlock lab 10
```

在第二个终端完成一次巡检。

```sh
jms status
jms run lab "id -un"
jms run lab "df -h /"
jms audit
jms lock
```

## 接入 AI

在已配置企业客户端的电脑上注册 MCP。Windows PowerShell 使用 `codex mcp add jms -- (Get-Command jms.exe).Source mcp serve`，macOS 和 Linux 使用以下命令。

```sh
codex mcp add jms -- "$(command -v jms)" mcp serve
```

可选安装 [jms-ops](skills/jms-ops)，将整个目录复制至 `~/.codex/skills/`。新开 AI 会话，由本人在终端解锁后尝试以下请求。

> 先确认当前解锁的是 lab，再检查根分区使用率和系统负载。如果资产不同或会话已过期，请停止。

| MCP 工具 | 用途 |
| --- | --- |
| `jms_status` | 确认目标与剩余授权时间 |
| `jms_assets` | 在解锁后刷新授权主机 |
| `jms_actions` | 获取可用的完整命令 |
| `jms_run` | 对当前目标执行一条允许的命令 |

## 命令速查

| 任务 | 命令 |
| --- | --- |
| 核验飞书身份 | `jms auth whoami` |
| 查看命令白名单 | `jms actions` |
| 查看主机负载 | `jms run lab "uptime"` |
| 查看内存 | `jms run lab "free -h"` |
| 查询本机最近 40 条事件 | `jms audit` |
| 提前结束授权 | `jms lock` |

## 常见问题

- **下载时出现 404**。运行 `gh auth status` 和 `gh repo view ACDM27/jms-cli` 检查账号及仓库权限。
- **doctor 失败**。确认使用企业构建并请管理员复核 SSH 主机公钥。不要跳过校验。
- **能看到资产但不能执行**。检查签名策略、堡垒机账号授权、当前解锁目标及命令白名单。单次最多授权 30 分钟。
- **AI 能重启服务吗？** 试点默认拒绝高风险操作，MCP 不提供审批和重启接口。服务器侧还应配置无 sudo 账号和[强制命令](server/jms-read)。本机日志无法替代独立审计。

## 开发和发布

使用 Go 1.26.2 和 PowerShell 7 运行 `./build.ps1`。提交到 main 或创建 PR 会触发测试、五平台编译和 Linux 安装校验。维护者推送与程序版本一致的新标签（例如 `v3.1.0-rc1`）后，[Actions](.github/workflows/release.yml) 自动上传五个 ZIP 和校验清单。带 rc 后缀的版本标记为预发布。

[详细操作与安全边界](GUIDE.md) · [企业离线签名](RELEASE.md) · [第三方声明](NOTICE.txt)
