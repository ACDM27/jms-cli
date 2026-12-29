# 企业离线签名 3.3.0-rc1 发布检查

以下流程仅适用于管理员单独签名的企业包。GitHub Actions 自动构建使用 [Sigstore 验签](SECURITY.md)，不能使用下列签名命令。

本版本适合受控试用。发行签名采用独立 Ed25519 清单签名，未使用 Windows Authenticode 或 Apple 公证。仅在可信渠道预先获得发行公钥和验签工具后再核验压缩包。不要信任与未知下载一起提供的验签工具。验签命令需要 Python 和 cryptography。

    python verify_release.py release/jms-3.3.0-rc1-windows-amd64.zip

将 SHA256SUMS.txt 及 SHA256SUMS.txt.sig 放在 ZIP 所在目录。已安装且独立信任的本版 jms verify release 也可核对整个发行目录的六个包。签名只覆盖清单中列出的 ZIP 文件。

构建环境为 Windows、PowerShell 7、Go 1.26.2、Python 3。执行 ./build.ps1 进行单元测试、模块校验、go vet 和五平台编译，再由发行负责人执行 python package.py。发行签名私钥使用 Windows 当前账号 DPAPI 存放在发行机本地，不随源码分发。为其他组织构建时应创建独立发行身份，同步更新 release.pub 和独立验签工具中的公钥。生产发布应把签名操作迁入独立的受控签名环境，业务 AI 不应有签名权限。

上线前需完成 Linux、macOS 实机验证、不同用户权限矩阵测试和独立代码安全复核。为 AI 配置专用低权限资产账号，必要时由堡垒机执行命令审批。只通过受控工具暴露 run，避免向模型授予可解密用户密钥的完整桌面权限。公网发行前要替换单位专用网关配置并确认依赖许可和产品发布授权。


MCP 采用官方 Go SDK，使用本地标准输入输出。源码包内 python smoke.py jms.exe 检查锁定状态，python smoke.py jms.exe ALIAS 在本人已解锁该别名时查询实时资产并执行一次 hostname。Linux 和 macOS 使用对应的可执行文件名。测试脚本仅做只读检查。
