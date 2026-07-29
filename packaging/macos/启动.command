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

wechat_stack_running() {
  "$PGREP_BIN" -x WeChat >/dev/null 2>&1 ||
    "$PGREP_BIN" -x Weixin >/dev/null 2>&1 ||
    "$PGREP_BIN" -x WeChatAppEx >/dev/null 2>&1 ||
    "$PGREP_BIN" -x WeChatHelper >/dev/null 2>&1 ||
    "$PGREP_BIN" -f '/Applications/(WeChat|Weixin)\.app/Contents/' >/dev/null 2>&1
}

if shadowrocket_running; then
  printf '检测到 Shadowrocket 正在运行。\n'
  if shadowrocket_proxy_ready; then
    UPSTREAM_PROXY="http://${SHADOWROCKET_HOST}:${SHADOWROCKET_PORT}"
    printf '已配置 Shadowrocket 作为下载器的上游出口。\n'
    printf '注意：上游出口不会自动把微信流量导入下载器；程序启动后会检查活动代理并显示诊断地址。\n\n'
    printf '如果微信没有采用下载器代理，请在“进入微信”页面右上角齿轮 → 网络代理设置中开启代理：\n'
    printf '地址 127.0.0.1，端口 2023，账号和密码留空。不要修改 Shadowrocket。\n\n'
    if wechat_stack_running; then
      printf '检测到微信及其连接可能已在运行。\n'
      printf '完全退出并重开微信只能清除旧连接，不能替代流量导入；请以程序的分层诊断为准。\n\n'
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
