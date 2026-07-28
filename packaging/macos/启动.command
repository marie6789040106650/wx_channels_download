#!/bin/zsh

set -u

PACKAGE_DIR="$(cd "$(dirname "$0")" && pwd)"
PROGRAM="$PACKAGE_DIR/wx_channels_download"
CONFIG="$PACKAGE_DIR/config.yaml"
PGREP_BIN="${WXCD_PGREP_BIN:-/usr/bin/pgrep}"
NC_BIN="${WXCD_NC_BIN:-/usr/bin/nc}"
OPEN_BIN="${WXCD_OPEN_BIN:-/usr/bin/open}"
OPEN_DELAY="${WXCD_OPEN_DELAY:-2}"
SHADOWROCKET_HOST="${WXCD_SHADOWROCKET_HOST:-127.0.0.1}"
SHADOWROCKET_PORT="${WXCD_SHADOWROCKET_PORT:-1082}"
UPSTREAM_PROXY=""

printf '\nwx_channels_download 本机版\n\n'

if [ ! -f "$PROGRAM" ] || [ ! -f "$CONFIG" ]; then
  printf '安装包不完整：程序和 config.yaml 必须与本文件放在同一文件夹。\n\n'
  printf '按回车键退出...'
  read -r
  exit 1
fi

chmod 0755 "$PROGRAM"
xattr -d com.apple.quarantine "$PROGRAM" 2>/dev/null || true

shadowrocket_running() {
  "$PGREP_BIN" -x Shadowrocket >/dev/null 2>&1 ||
    "$PGREP_BIN" -x MacPacketTunnel >/dev/null 2>&1
}

shadowrocket_proxy_ready() {
  "$NC_BIN" -z -w 1 "$SHADOWROCKET_HOST" "$SHADOWROCKET_PORT" >/dev/null 2>&1
}

if shadowrocket_running; then
  printf '检测到 Shadowrocket 正在运行。\n'
  if shadowrocket_proxy_ready; then
    UPSTREAM_PROXY="http://${SHADOWROCKET_HOST}:${SHADOWROCKET_PORT}"
    printf '已自动启用共存模式，网络将继续通过 Shadowrocket。\n\n'
    if "$PGREP_BIN" -x WeChat >/dev/null 2>&1 ||
      "$PGREP_BIN" -x Weixin >/dev/null 2>&1; then
      printf '重要：Shadowrocket 的 TUN 模式可能保留微信已有的网络连接。\n'
      printf '如果微信里没有出现下载按钮，请完全退出微信后重新打开一次；无需关闭 Shadowrocket。\n\n'
    fi
  else
    printf '未检测到 Shadowrocket 本地代理入口，将使用系统当前网络继续启动。\n'
    printf '本程序不会关闭或修改 Shadowrocket。\n\n'
  fi
fi

(sleep "$OPEN_DELAY"; "$OPEN_BIN" "http://127.0.0.1:2022/library") >/dev/null 2>&1 &

printf '程序启动后会自动打开“内容工作台”，可筛选公众号文章和视频号作品。\n'
printf '保持此窗口打开；使用结束后按 Control+C 安全退出。\n\n'

cd "$PACKAGE_DIR"
if [ -n "$UPSTREAM_PROXY" ]; then
  exec "$PROGRAM" --config "$CONFIG" --upstream-proxy "$UPSTREAM_PROXY"
fi
exec "$PROGRAM" --config "$CONFIG"
