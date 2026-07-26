#!/bin/bash

set -u

PACKAGE_DIR="$(cd "$(dirname "$0")" && pwd)"
PROGRAM="$PACKAGE_DIR/wx_channels_download"
CONFIG="$PACKAGE_DIR/config.yaml"

printf '\nwx_channels_download 本机版\n\n'

if [ "$(uname -m)" != "x86_64" ]; then
  printf '此安装包仅支持 Intel Mac（x86_64）。\n'
  printf 'Apple 芯片 Mac 请下载 arm64 版本。\n\n'
  read -r -p "按回车键退出..."
  exit 1
fi

if [ ! -f "$PROGRAM" ] || [ ! -f "$CONFIG" ]; then
  printf '安装包不完整：程序和 config.yaml 必须与本文件放在同一文件夹。\n\n'
  read -r -p "按回车键退出..."
  exit 1
fi

chmod 0755 "$PROGRAM"
xattr -d com.apple.quarantine "$PROGRAM" 2>/dev/null || true

if pgrep -x Shadowrocket >/dev/null 2>&1 && grep -Eq '^[[:space:]]*system:[[:space:]]*true' "$CONFIG"; then
  printf '检测到 Shadowrocket 正在运行。\n'
  printf '为避免代理冲突，请先退出 Shadowrocket，或改用 Shadowrocket 共存配置。\n\n'
  read -r -p "按回车键退出..."
  exit 1
fi

(sleep 2; open "http://127.0.0.1:2022") >/dev/null 2>&1 &

printf '程序启动后会自动打开管理页面。\n'
printf '保持此窗口打开；使用结束后按 Control+C 安全退出。\n\n'

cd "$PACKAGE_DIR"
exec "$PROGRAM" --config "$CONFIG"
