# 声桥 Voice Bridge

**对着手机说，文字出现在电脑光标处。** 台式机没麦克风，也能用自己熟悉的安卓输入法听写。声桥负责把文字送完最后十米。

[支持作者与商业合作](#支持作者与商业合作) · [非商业使用许可](#许可证)

## 直接下载

| 平台 | 下载 | 使用方式 |
| --- | --- | --- |
| Windows 10 / 11 x64 | [下载免安装 EXE](https://github.com/guhz18/VoiceBridge/raw/refs/heads/main/downloads/TypeMobileWiFi.exe) | 双击打开 |
| Linux x86-64 | [下载便携版 tar.gz](https://github.com/guhz18/VoiceBridge/raw/refs/heads/main/downloads/TypeMobileWiFi-linux-x64.tar.gz) | 解压运行，需要 GTK 3，自动输入需要 AT-SPI |
| Android 8.0 及以上 | [下载已签名 APK](https://github.com/guhz18/VoiceBridge/raw/refs/heads/main/downloads/TypeMobileWiFi.apk) | 安装后打开「声桥」，不需要更换输入法 |

[版本发布页](https://github.com/guhz18/VoiceBridge/releases) · [SHA-256 校验值](downloads/SHA256SUMS.txt) · [完整使用说明](使用说明.md)

## 三步开始

1. 电脑和手机连接同一个可信 Wi-Fi，在电脑上打开声桥。
2. 打开 Android 端的「扫码连接电脑」，扫描自己电脑窗口里的二维码。
3. 在电脑上点选想要输入的地方，用手机输入法听写或打字。检测到输入光标时自动同步，无需点发送。

<img src="docs/pair.png" alt="声桥电脑端扫码界面示意，示例二维码不能配对" width="640">

图中为演示码。配对时请扫描程序生成的一次性二维码。

### 换个输入框，或者用远程桌面

换位置前，先点手机的「新片段」。听写过程中尽量保持电脑光标不动，方便同步改词。检测不到光标时，声桥会等待，保留原剪贴板。**仅在手动点「发送」且无法上屏时**，声桥才会把文字复制到电脑剪贴板。成功发送后手机清空当前片段。

远程办公时，手机先与同网的本地电脑配对。若远程窗口无法直接输入，可在本机取得剪贴板文字后，通过已开启的远程剪贴板共享粘贴过去。

### 数据与兼容性

声桥不申请麦克风权限，不采集音频。手机输入法自行处理语音识别，是否联网取决于输入法。手机和电脑之间使用 TLS 传输文字。历史记录在两端各自保存，电脑端为明文，避免传输敏感信息。部分自绘编辑器、管理员窗口和远程窗口可能不支持自动上屏。本版手机端仅支持 Android。

## 支持作者与商业合作

如果声桥帮你省下了打字的时间，欢迎用微信扫码打赏，支持后续开发。**打赏完全自愿，金额随意。**

<p align="center">
  <a href="docs/wechat-pay.png"><img src="docs/wechat-pay.png" alt="微信支付收款码，点击查看原图" width="320"></a>
</p>

想加作者微信、交流使用体验或洽谈合作，可以在**付款备注**里留下微信号和来意，方便作者添加你。

- 加好友交流可备注 `交流 + 你的微信号`
- 商业授权或定制开发可备注 `合作 + 你的微信号 + 需求简述`

也可以通过 [GitHub Issues](https://github.com/guhz18/VoiceBridge/issues/new) 说明合作方向，无需打赏。请勿在公开 Issue 中留下私人联系方式。

**商业化前须取得作者的书面许可。** 打赏、留言或添加好友均不代表已获得授权。

## 许可证

主分支采用[声桥非商业使用许可协议](LICENSE)。你可以免费学习、使用、修改和分享声桥，限非商业用途。销售软件、集成到商业产品、提供收费服务或通过广告变现等，须事先取得作者 [@guhz18](https://github.com/guhz18) 的书面许可。

本次变更不追溯已发布的 [v1.0.0](https://github.com/guhz18/VoiceBridge/releases/tag/v1.0.0)。该版本的源码和三端程序仍适用[发布时的 MIT 许可证](https://github.com/guhz18/VoiceBridge/blob/v1.0.0/LICENSE)。第三方库与字体遵循各自的[许可声明](desktop/NOTICE.txt)。

## 项目结构

- `downloads` 存放三端下载文件和校验清单。`dist` 是自行构建时的本地输出目录。
- `desktop` 为 Go 桌面程序。Windows 使用 Win32 与 UI Automation，Linux 动态调用 GTK 3 并通过 AT-SPI 编辑文本。两端共享二维码、字体、渲染、TLS 和历史逻辑。
- `android` 为原生 Java 客户端。只声明 INTERNET 和 CAMERA 权限，使用 ZXing 本地识别配对码。
- `tests/ClientCheck.java` 使用实际 APK 编译的 Link 类和 ZXing，从桌面渲染图中读码并发起连接。该测试不需要手机。

## 在 Windows 重建

使用 PowerShell 7，Go 1.24.6 或更新版本、JDK 17 或 19、Android SDK Platform 34 与 Build Tools 34.0.0、Python 3。设置 `ANDROID_HOME` 和 `JAVA_HOME` 后运行 `./build.ps1`。若工作区中已有 `.tools/go/bin/go.exe`，脚本会优先采用本地 Go。首次构建需要下载 Go 模块和 ZXing。构建后运行版本不需要这些开发工具。

安卓构建脚本首次生成本地签名文件 `.tools/shengqiao.p12` 和 `.tools/shengqiao.pass`。请将两者当作私密材料妥善保存，构建更新包时需要相同签名。发布包和源码归档均不包含它们。

可单独构建桌面程序。在 `desktop` 中使用 `go build -ldflags="-s -w -H=windowsgui" -o TypeMobileWiFi.exe .`，或在 Linux 使用 `CGO_ENABLED=0 go build -ldflags="-s -w" -o TypeMobileWiFi .`。字体已随源码提供。新增中文界面文案时可用 FontTools 和 Noto Sans SC 可变字体执行 `python desktop/subset.py /path/to/NotoSansSC-VF.ttf`。

## 验证

- 在 `desktop` 中执行 `go test ./...` 与 `go vet ./...`。核心测试覆盖中文及表情增量、手动发送去重、自动等待不改剪贴板、剪贴板失败、历史更新、配对凭证及暂停。
- Windows 上构建 APK 后，配置 `TEST_JDK` 为 JDK 根目录，执行 `go test -count=1 -run TestRenderAndAndroid -v`。测试会临时在私有 IPv4 地址上监听，使用模拟输出端，不需要放行防火墙。
- 设置 `TEST_NATIVE=1` 启用带窗口的原生输入集成测试。Windows 需让新建的 TypeMobile Focus Test 输入框获得焦点，Linux 需要可用的 GTK 和 AT-SPI 会话。测试只接受自身的输入控件。

## 交互约定

二维码内容为 `typewifi://IPv4:port/token#pin`。客户端固定本次证书的 SHA-256 指纹，TLS 内使用单行命令。凭证只允许一部手机成功配对一次，无预置证书、账户或云服务。

| 客户端命令 | 行为 |
| --- | --- |
| `TYPEWIFI/1 token` | 在 TLS 连接上配对 |
| `TEXT payload` | 当前片段的完整 UTF-8 文本，使用不带填充的 URL-safe Base64。实时更新不会自动写剪贴板。 |
| `SEND payload` | 手动提交同一个片段，仅在直接输入失败后尝试写剪贴板，成功后结束该片段 |
| `NEW` | 清除本次同步基准，电脑端已有文字保留 |
| `PING` | 心跳和暂停状态 |

服务端按命令返回 `OK`、`CLIP`、`WAIT`、`MOVED`、`RESET`、`PAUSED`、`INVALID`、`HISTORY`、`COPY_FAILED` 或 `EXPIRED`。断线时手机保留草稿，不会自动重新提交未确认的文字。网络中断恰好发生在上屏与确认之间时，需要人工核对电脑已有内容。
