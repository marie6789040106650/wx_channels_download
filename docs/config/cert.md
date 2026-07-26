---
title: 自定义根证书
---

# 自定义根证书

程序默认在每台设备上生成独立根证书，不再内置或共享根证书私钥。启动时会检查有效期，在进入续期窗口后生成新证书、安装并验证新证书，再清理同名旧证书。

## 配置键

- cert.directory：本机证书及私钥目录；留空时使用当前用户配置目录
- cert.name：证书名称（CN）；默认 `wx_channels_download Local CA`
- cert.validityDays：新证书有效天数；默认 397
- cert.renewBeforeDays：到期前多少天自动续期；默认 30
- cert.file：明确指定的 PEM 证书路径
- cert.key：明确指定的 PKCS#8 PEM 私钥路径

## 示例（config.yaml）

```yaml
cert:
  directory: ""
  name: "wx_channels_download Local CA"
  validityDays: 397
  renewBeforeDays: 30
  file: ""
  key: ""
```

## 生效规则

- 未设置 `cert.file` 和 `cert.key` 时，自动生成并维护本机证书
- `cert.file` 和 `cert.key` 必须同时配置；配置错误时程序会停止，不会静默回退
- macOS 只把证书加入当前用户的默认钥匙串，不修改系统钥匙串
- 私钥文件权限固定为仅当前用户可读写（0600）
- 自动续期会通过证书指纹验证，避免把同名旧证书误认为当前证书

## 注意事项

- 证书与私钥必须匹配（同一对密钥/证书），且证书必须是 CA
- 删除本机证书可运行程序的 `uninstall` 命令
- Windows 安装/卸载证书涉及管理员权限；详见“根证书指南”
