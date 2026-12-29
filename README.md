# JMS CLI

[Apache-2.0](LICENSE) · [安全报告与发布验签](SECURITY.md)

[![Build and release](https://github.com/ACDM27/jms-cli/actions/workflows/release.yml/badge.svg?branch=main)](https://github.com/ACDM27/jms-cli/actions/workflows/release.yml)
[![预发布](https://img.shields.io/badge/preview-v3.3.0--rc1-orange)](https://github.com/ACDM27/jms-cli/releases/tag/v3.3.0-rc1)
![平台](https://img.shields.io/badge/Windows%20%7C%20macOS%20%7C%20Linux-2563eb)

通过 JumpServer 为运维人员和 AI 助手提供只读巡检。本人完成飞书授权后，AI 可在签名策略和堡垒机共同允许的范围内查询负载、磁盘和内存。用完随时锁定。

[安装](#安装) · [首次连接](#首次连接) · [接入-ai](#接入-ai) · [命令速查](#命令速查) · [管理员指南](ADMIN.md) · [版本下载](https://github.com/ACDM27/jms-cli/releases)

> [!IMPORTANT]
> **JMS CLI 已开放下载。** 通用客户端不含真实网关、个人配置或密钥。请向管理员领取企业接入地址或本机签名包。首次导入新公钥需要额外的本人 JumpServer 授权。详见[接入指南](ONBOARD.md)。

## 安装

无需登录 GitHub，直接从[版本下载页](https://github.com/ACDM27/jms-cli/releases/tag/v3.3.0-rc1)选择系统对应的 ZIP，按[验签说明](SECURITY.md)验证后解压。下载客户端不会授予服务器访问权限。

如需脚本安装，请准备已登录的 [GitHub CLI](https://cli.github.com/) 和 Python 3.9+，复制对应的一行即可。可先查看[安装脚本](install.py)。

**Windows x64 · PowerShell**

```powershell
gh api -H "Accept: application/vnd.github.raw+json" "repos/ACDM27/jms-cli/contents/install.py?ref=v3.3.0-rc1" | python -I -
```

**macOS / Linux · Intel、AMD 64 位或 ARM64**

```bash
gh api -H 'Accept: application/vnd.github.raw+json' 'repos/ACDM27/jms-cli/contents/install.py?ref=v3.3.0-rc1' | python3 -I -
```

脚本按系统架构下载 ZIP，通过 GitHub CLI 验证 Sigstore 构建证明、版本标签、SHA-256 和程序版本，再替换用户目录中的同名程序。无需管理员权限，不修改 SSH 密钥、策略或 PATH。自动构建包未做平台签名或企业签名，摘要和包来自同一 GitHub Release。

| 环境 | 验证安装 | 当前终端启用短命令 |
| --- | --- | --- |
| PowerShell | `& "$HOME\.local\bin\jms.exe" version` | `$env:Path = "$HOME\.local\bin;$env:Path"` |
| bash / zsh | `~/.local/bin/jms version` | `export PATH="$HOME/.local/bin:$PATH"` |

预期输出为 `3.3.0-rc1`。也可以在[下载页](https://github.com/ACDM27/jms-cli/releases/tag/v3.3.0-rc1)手动下载对应 ZIP 和 `provenance.json`，按[验签说明](SECURITY.md)验证后解压。ZIP 包含可选的 Codex Skill，脚本仅安装 CLI。

## 首次连接

先在本机配置 [飞书官方 CLI](https://github.com/larksuite/cli)。将示例域名替换为管理员提供的接入地址。已下发本机签名包时省略 `--site`。Windows 新设备可追加 `--windows` 使用当前账号加密密钥。

```sh
jms onboard --site https://enroll.example.org
```

扫码后自动取得本人签名策略，核验网关和已有个人公钥，同步授权资产。全新设备会在本地生成密钥，并在本人授权后导入公钥。接入成功即启用只读巡检，不必每十分钟解锁。已登录时可追加 `--reuse`，仍需在线核验。

升级或主动锁定后，运行 `jms auth login` 扫码。使用 `jms asset list` 返回的授权别名替换 `lab`。

```sh
jms doctor
jms auth whoami
jms asset list
```

直接在当前终端巡检。状态 `ready` 表示飞书身份已核验。每次查询还需验证签名策略、实时资产和 SSH 授权。

```sh
jms status
jms run lab "id -un"
jms run lab "df -h /"
jms audit
jms lock
```

## 接入 AI

在已完成接入的电脑上注册 MCP。Windows PowerShell 使用 `codex mcp add jms -- (Get-Command jms.exe).Source mcp serve`，macOS 和 Linux 使用以下命令。

```sh
codex mcp add jms -- "$(command -v jms)" mcp serve
```

可选安装 [jms-ops](skills/jms-ops)，将整个目录复制至 `~/.codex/skills/`。新开 AI 会话，由本人在终端登录后尝试以下请求。

> 先确认授权列表中有唯一的 lab，再检查根分区使用率和系统负载。如果资产不同或会话已过期，请停止。

| MCP 工具 | 用途 |
| --- | --- |
| `jms_status` | 检查飞书只读或限时会话状态 |
| `jms_assets` | 从堡垒机刷新授权主机 |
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

- **下载时出现 404**。请从[发布列表](https://github.com/ACDM27/jms-cli/releases)确认版本与文件名。
- **doctor 失败**。确认已运行 jms onboard并请管理员复核 SSH 主机公钥。不要跳过校验。
- **能看到资产但不能执行**。检查签名策略、堡垒机账号授权及命令白名单。
- **本机密钥**。Windows 当前账号加密的密钥可自动使用。口令密钥用于 MCP 时需先由本人加入系统 ssh-agent，或使用可选的 `jms unlock lab 10` 限时会话。
- **结束巡检**。`jms lock` 停止后续请求，不会退出独立的飞书客户端。只读模式允许当前系统账号下的程序访问所有策略内的授权资产。共用电脑请用独立系统账号。高风险操作仍须独立审批，未配置时拒绝。
- **AI 能重启服务吗？** 试点默认拒绝高风险操作，MCP 不提供审批和重启接口。服务器侧还应配置无 sudo 账号和[强制命令](server/jms-read)。本机日志无法替代独立审计。

## 开发和发布

使用 Go 1.26.2 和 PowerShell 7 运行 `./build.ps1`。提交到 main 或创建 PR 会触发测试、五平台编译和 Linux 安装校验。维护者推送与程序版本一致的新标签（例如 `v3.3.0-rc1`）后，[Actions](.github/workflows/release.yml) 自动上传五个 ZIP 和校验清单。带 rc 后缀的版本标记为预发布。

[详细操作与安全边界](GUIDE.md) · [企业离线签名](RELEASE.md) · [第三方声明](NOTICE.txt)
