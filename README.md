# 微信视频号下载器

体积小、使用简单、支持 macOS 和 Windows 系统。

## 分享链接在线解析

获取视频号分享链接，如 https://weixin.qq.com/sph/Axv548mzBF 后，可打开下面页面直接获取视频链接

https://sph.litao.workers.dev/

[![在线解析分享链接](./docs/assets/sph.png)](https://sph.litao.workers.dev/)


## 使用说明

下载[本 fork 的构建包](https://github.com/marie6789040106650/wx_channels_download/releases)。首次打开会为本机生成独立证书、安装到当前用户证书库，然后启动服务。

Intel Mac 普通用户请下载 Release 中名称包含 `macOS-Intel-普通版` 的 ZIP，
解压后双击 `启动.command`。使用说明、程序和已经正确命名的配置文件均包含在压缩包内。
证书只需首次安装；以后每次下载前仍需运行 `启动.command`，下载结束后按
`Control+C` 退出。

普通版会自动检测 Shadowrocket 的本地代理入口，将其作为下载器的上游出口；
它不会开启第二套 TUN，也不会关闭或修改 Shadowrocket。这个上游只处理已经
进入下载器 `2023` 端口的流量，不能保证被 Shadowrocket Packet Tunnel 接管的
微信流量会进入下载器。请以启动时的“活动网络代理”提示和
`http://127.0.0.1:2023/diagnostics` 为准；仅重启微信不能证明问题已经解决。
如果诊断计数没有增长，请在微信“进入微信”页面右上角齿轮的“网络代理设置”
中开启代理，地址填写 `127.0.0.1`，端口填写 `2023`，账号和密码留空；保持
Shadowrocket 原有状态，不需要增加规则、脚本或模块。
下载结束后按 `Control+C` 只会退出本程序。

启动后浏览器会打开本机“内容工作台”。公众号和视频号内容可以分页显示，
支持搜索、多选、全选当前页和批量创建下载任务。视频号接口返回真实标签或
常用话题时，还可以按标签筛选。下载任务页的“全部暂停”会持续暂停，直到用户
手动恢复。

当前产品形态和验收进度见 [PROJECT.md](./PROJECT.md)。

当终端提示「代理服务启动成功」就说明可以使用了。

![正常使用](./docs/assets/app_screenshot1.png)

> 已安装证书会跳过安装证书步骤。

打开微信 PC 端，点击需要下载的视频，在视频下方的操作按钮一栏，会多出一个下载按钮，如下所示

![视频下载按钮](./docs/assets/screenshot1.png)

如果没有，在页面侧边或底部会有悬浮按钮，拥有相同的功能

| 首页推荐 | 视频详情页 |
| --- | --- |
| ![首页推荐](docs/assets/fixed_btn1.jpg) | ![视频详情页](docs/assets/fixed_btn2.jpg) |


等待视频开始播放，然后暂停视频，点击下载按扭即可下载视频。下载成功后，会在上方显示已下载的文件，下载文件名最后面会标志该视频质量。

![视频下载成功](./docs/assets/screenshot2.png)

下载按钮默认会下载视频号默认质量的视频（即当前播放的视频，一般都是体积最小的），可以在下拉菜单下载其他质量的视频


## 开发说明

先以 管理员身份 启动终端，然后 `go run main.go` 即可。

## 打包

参考 `build/build.sh` 脚本。

## 感谢

前端解密部分参考自
<br>
https://github.com/kanadeblisst00/WechatVideoSniffer2.0
<br>

后端解密代码来自
<br>
https://github.com/Hanson/WechatSphDecrypt


## ⚠️ 免责声明

```text
本项目为开源项目
仅用于技术交流学习和研究的目的
请遵守法律法规,请勿用作任何非法用途
否则造成一切后果自负
若您下载并使用即视为您知晓并同意
```
