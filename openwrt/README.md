# openwrt/lightcat-redial —— 把重拨管家 CLI 装到 OpenWrt 路由器

这**不是**完整 LightCat（TR-069 ACS 不会装在路由器上）。这里只打包
`lightcat redial` 子命令，能力与 [luci-app-modem-redial](https://github.com/aishlai/luci-app-modem-redial)
的命令行等价：

| 命令 | 作用 |
|---|---|
| `lightcat-redial --status` | 状态（IP / 连接 / 拨号模式 / WAN） |
| `lightcat-redial --start` | 后台重拨换 IP（立刻打印 STARTED） |
| `lightcat-redial --cron` | 定时任务入口 |
| `lightcat-redial --test-udp` | 测 UDP 连通性 |
| `lightcat-redial --test-ntfy` | 发测试通知 |
| `lightcat-redial --show-qos-log` / `--clear-qos-log` | QoS 历史 |
| `lightcat-redial --watchdog --fg` | UDP 监测守护（procd 拉活） |

## 构建 CLI 二进制

在开发机上交叉编译（OpenWrt 常见架构）：

```bash
# 例：aarch64
GOOS=linux GOARCH=arm64 GOWORK=off \
  go build -trimpath -ldflags "-s -w" \
  -o openwrt/lightcat-redial/files/lightcat-redial \
  ./cmd/lightcat

# 例：mipsle（老路由器）
GOOS=linux GOARCH=mipsle GOMIPS=softfloat GOWORK=off \
  go build -trimpath -ldflags "-s -w" \
  -o openwrt/lightcat-redial/files/lightcat-redial \
  ./cmd/lightcat
```

然后在 OpenWrt SDK / 源码树：

```bash
cp -a openwrt/lightcat-redial package/network/utils/
make package/lightcat-redial/compile V=s
```

产物是 `lightcat-redial_1.7.0_all.ipk`（`PKGARCH=all`，二进制按目标架构自选）。

## 与 luci-app-modem-redial 的差异

- 无 LuCI JS 界面（配置走 UCI 注释 + 环境变量 / 参数）；
- 无 IPK 自动升级浮层（`lightcat-redial --update` 可用，升级的是 LightCat 主程序语义）；
- 数据库默认 `/etc/lightcat/lightcat.db`，多设备语义在完整 LightCat 侧。
