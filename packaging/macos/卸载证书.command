#!/bin/zsh

set -u

PACKAGE_DIR="$(cd "$(dirname "$0")" && pwd)"
PROGRAM="$PACKAGE_DIR/wx_channels_download"
CONFIG="$PACKAGE_DIR/config.yaml"

if [ ! -f "$PROGRAM" ] || [ ! -f "$CONFIG" ]; then
  printf '安装包不完整，无法运行卸载程序。\n'
  printf '按回车键退出...'
  read -r
  exit 1
fi

chmod 0755 "$PROGRAM"
xattr -d com.apple.quarantine "$PROGRAM" 2>/dev/null || true
"$PROGRAM" --config "$CONFIG" uninstall

printf '\n本机私钥仍保留在：\n'
printf '%s\n' "$HOME/Library/Application Support/wx_channels_download/certs"
printf '如不再使用，可以在 Finder 中手动删除该 certs 文件夹。\n\n'
printf '按回车键退出...'
read -r
