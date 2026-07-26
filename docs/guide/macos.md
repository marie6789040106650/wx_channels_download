---
title: macOS 运行
---

# macOS 运行

macOS 运行步骤已合并到 [下载并运行](./start.md#macos)。

本机版本首次启动会为当前设备生成独立根证书，并安装到当前用户的默认钥匙串。私钥保存在 `~/Library/Application Support/wx_channels_download/certs`，不会上传，也不会写入仓库。

证书默认有效 397 天，并在到期前 30 天自动续期。续期只会在程序启动时检查；新证书安装并按指纹验证成功后，程序才会清理同名旧证书。
