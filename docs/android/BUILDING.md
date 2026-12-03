# Android 源码移植构建

这是 XDial 的独立 Android 测试移植，包名 `dev.xdial.port`，不是上游官方发行。
当前源码基线为上游标签 `v0.9.12`（提交 `b66ccf52484582834d30a1ecf7e7157d96cbc6c6`），由最初基于 `v0.9.1`（提交 `9672ecc26cca5db6dd9f77a06561e62788c1993b`）的移植合并上游而来。Android 版本号跟随上游基线（0.9.12 = versionCode 91200）。
2026-12-03 合并时，上游远程 main 与 `v0.9.12` 提交相同（annotated tag 对象 SHA
`ca7b1eb5130ffe9ddaae72f90e167be2d0714f39`）。合并无冲突：移植对上游代码只增改 `core/libbox` 的 Android 平台文件、
`core/engine/sslcon.go` 与 sslcon 补丁，上游 v0.9.1→v0.9.12 未改动这些文件。上游 Release 只提供 macOS 的 `XDial.app`，
未执行其中任何二进制。

## 架构

- Java 原生 Activity、Android Keystore AES-GCM 配置存储、前台 VpnService。
- SagerNet gomobile 将原仓库 `core/libbox` 绑定为 AAR，保留 `with_gvisor,with_utls`、AnyConnect、Tailscale 和原代理协议。
- 原 `GenerateNEConfig` / `BuildConnectionPlan` / `Libbox` 执行移动端配置生成、场景路由、DNS 与协议生命周期。Android 不另写逐流路由器。
- Android 12+ 以 `registerBestMatchingNetworkCallback` 监听系统选出的基础网络，Android 8–11 使用通用 Internet NetworkRequest；不固定 Wi-Fi / 蜂窝优先级。
- Android 提供完整接口快照（名称、索引、MTU、标志、地址）和系统选定的默认 Network；不依赖被 Android 限制的 Go netlink 查询。
- VpnService 在核心打开 TUN 时建立双栈入口，捕获 `0.0.0.0/0` 和 `::/0`。核心以非阻塞、独立 dup 的 fd 运行。失败回收入口；断开等待实际核心清理完成。
- 系统 `protect` 与 `Network.bindSocket` 保护核心 socket。本应用 UID 排除在自己创建的 VPN 外，覆盖 sslcon 等直接创建的连接，避免递归接管。
- Android 自身每用户仅支持一个活动 VPN；不提供 macOS 的多 VPN 叠加承诺。
- 修改配置、切换场景需先断开。尚未实现 Android 的候选场景无中断提交、自动启动或 always-on 支持；不假称复现了 macOS 的完整事务模型。

## 工具链

本次实际使用：Go 1.26.5、Temurin JDK 17.0.20.1+1、Android SDK platform 36、build-tools 36.0.0、NDK 27.1.12297006、SagerNet gomobile/gobind v0.1.13。
工具只放在仓库的 `build/` 下：Go/JDK/gomobile 在 `build/android-tools/`，没有系统 SDK 时可把 SDK 装在 `build/android-sdk/`（脚本会自动使用）。不需要 Gradle，不修改宿主全局 Java/Go 配置。
脚本把 `GOCACHE` 固定在 `build/android-tools/gocache`：Go 按路径索引只读模块缓存，若模块缓存目录被替换过，共用的全局缓存会给出「no required module provides package」这类误报。
迁移机器时不要用按文件名过滤密钥的方式复制 Go 模块缓存或 GOROOT（会误删 `go/token`、`nacl/secretbox` 等正常源码），应重新下载。

已备好这些依赖的本机，可在仓库根目录执行：

```sh
bash scripts/android/build-apk.sh
```

也可显式传入工具路径：

```sh
export ANDROID_HOME="$HOME/Library/Android/sdk"
export ANDROID_NDK_HOME="$ANDROID_HOME/ndk/27.1.12297006"
export JAVA_HOME="/path/to/jdk-17/Contents/Home"
export GOPATH="$PWD/build/android-tools/gopath"
export GOBIN="$PWD/build/android-tools/bin"
export PATH="/path/to/go1.26.5/bin:$GOBIN:$JAVA_HOME/bin:$PATH"
go install github.com/sagernet/gomobile/cmd/gomobile@v0.1.13
go install github.com/sagernet/gomobile/cmd/gobind@v0.1.13
bash scripts/android/build-apk.sh
```

脚本先调用仓库原有 `scripts/prepare-patched-go-mod.sh` 应用 sing-box、Tailscale、sslcon 的本地补丁，随后编译 ARM64/ARMv7 原生库，使用 SDK 的 aapt2、javac、d8 打包并签名。
源码归档包含本次 Go 模块源码缓存（`build/android-tools/gopath/pkg/mod`）和构建/测试脚本；Go 编译器、JDK、Android SDK/NDK 仍需安装。
编译可复现同一功能和版本；签名私钥、ZIP 时间戳和绝对路径会影响 APK 字节哈希，不承诺跨机器逐字节相同。

产物：`deliverables/XDial-Android-<versionName>.apk`，版本取自 `android/AndroidManifest.xml`。

## 私有测试签名

首次构建在 `build/android-signing/` 生成专用 RSA 3072 位测试密钥与随机密码，后续构建复用。
该目录不提交 Git、不进入源码归档、不公开。要继续覆盖升级，请私下备份这一目录；换密钥后 Android 不能直接覆盖安装已有包。
本次证书 SHA-256：`54de45e7cfd4726cc4aa62489e9320db259548379a5e76fc08c2a4521b2c469e`。

## 内置企业默认配置（私有构建）

企业规则、端点只放在 git 忽略的 `PrivateConfig/` 中，不进入仓库与源码包。`PrivateConfig/android/company-profile.json` 存在时（XDial 配置文件格式，不含账号密码），`build-apk.sh` 会把它打进 APK 的 `assets/company-profile.json`：

- 全新安装、或旧配置里没有按 Wi-Fi 切换的场景时，首次打开会载入它；已填写的同一 VPN 服务器账号沿用，其它线路保留。每次安装只做一次。
- 「重置全部配置」恢复为该配置。
- 连接前若场景用到的 VPN 线路缺用户名或密码，不会发起登录，而是引导填写。

文件不存在时构建与行为同公开版。

### 公开版与私有版

本仓库是公开的，Releases 也公开可下载：

- **公开 Release 只放公开版**：`PUBLIC=1 bash scripts/android/build-apk.sh` 不打包 `PrivateConfig`，产物名为 `XDial-Android-<版本>-public.apk`。
- 上传前对每个文件运行 `scripts/android/check-public-release.sh <文件…>`：APK 内含 `company-profile.json`、或任何文件出现企业名称时拒绝。
- 内置企业配置的私有版只发布到私有仓库，不进入公开 Release。

飞机网络（高延迟、整段断流、UDP 被封）回归：`go build -o build/fakeanyconnect ./test/android/fakeanyconnect && build/fakeanyconnect -listen 0.0.0.0:18443 > build/android-evidence/fakeanyconnect.log 2>&1`（需先按上文设置 `GOWORK`；脚本从该日志判断是否重建了隧道），模拟器 `adb root` 后运行 `python3 scripts/android/verify-plane.py <标签>`。不需要企业账号。

私有构建发布前，在 `PrivateConfig/android/` 中运行完整测试矩阵（安装升级、分流、Wi-Fi 切换、保持常连、四种屏幕尺寸界面、工具与回归），企业账号密码只从环境变量读取。

## 验证入口

```sh
# 原配置与移动核心的定向回归，需要符合 Makefile 的 validator 标签
export GOWORK="$PWD/build/patched-go/xdial.work"
go build -tags with_gvisor,with_utls,with_clash_api,with_tailscale \
  -o build/android-tools/bin/sing-box github.com/sagernet/sing-box/cmd/sing-box
PATH="$PWD/build/android-tools/bin:$PATH" \
  go test -tags with_gvisor,with_utls ./core/config ./core/libbox

# 只在独立 Android 测试模拟器运行，不操作真机或宿主网络
bash scripts/android/build-probe.sh
go run -tags with_gvisor,with_utls ./test/android/endpoint
# 另一终端：先将 APK 和 build/android-probe/xdial-probe.apk 安装至 emulator-5580
python3 scripts/android/verify-emulator.py
```

测试端点仅监听 Mac 的 `127.0.0.1:18480`（HTTP）、`127.0.0.1:18481`（UDP）、`127.0.0.1:18388`（Shadowsocks），不会创建宿主 TUN、改代理或改 DNS/路由。
Shadowsocks 服务端仅把模拟器的 `10.0.2.2:18480/18481` 映射到这些回环端点，拒绝其他目的地。
测试 App 的 UID 与 XDial 不同；因此 HTTP、UDP、DNS 测试真实经过 VPN，不是从被排除的 XDial 自身进程发起。
FixtureRunner 是独立、同签名的测试 APK，仅用于注入公开的假凭据。交付 APK 不包含它。

## 许可

XDial 及本次新增代码保留 MIT。链接的 sing-box 等依赖有 GPLv3 等各自许可，因此 APK 不能被描述为“全部 MIT”。
对应源码随交付提供；完整依赖声明及许可证见 `android/assets/THIRD_PARTY_NOTICES.txt`、`android/assets/GPL-3.0.txt` 和各模块的 LICENSE 文件。
未上传公开 Release、应用商店或上游 PR。

接口依据：[Android VPN 指南](https://developer.android.com/develop/connectivity/vpn)、[ConnectivityManager 官方 API](https://developer.android.com/reference/android/net/ConnectivityManager)。
