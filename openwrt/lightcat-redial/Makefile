# OpenWrt package: lightcat-redial
# 把 LightCat 的重拨管家 CLI 装到路由器上（无 LuCI 依赖的纯命令行）。
#
# 用法（在 OpenWrt SDK / 源码树里）：
#   cp -a openwrt/lightcat-redial package/network/utils/
#   make package/lightcat-redial/compile V=s
#
# 装好后：
#   /usr/bin/lightcat-redial --status
#   /usr/bin/lightcat-redial --start
#   /etc/init.d/lightcat-watchdog enable && /etc/init.d/lightcat-watchdog start
#
# 说明：完整 LightCat（TR-069 ACS）不装在路由器上；这里只装重拨 CLI，
# 能力与 luci-app-modem-redial 的命令行等价（状态/重拨/UDP/ntfy/watchdog）。

include $(TOPDIR)/rules.mk

PKG_NAME:=lightcat-redial
PKG_VERSION:=1.7.0
PKG_RELEASE:=1

PKG_BUILD_DIR:=$(BUILD_DIR)/$(PKG_NAME)-$(PKG_VERSION)

include $(INCLUDE_DIR)/package.mk

define Package/lightcat-redial
  SECTION:=net
  CATEGORY:=Network
  TITLE:=LightCat modem redial CLI (change public IP / lift UDP QoS)
  DEPENDS:=+libc
  PKGARCH:=all
endef

define Package/lightcat-redial/description
  Command-line redial helper from LightCat: toggle Huawei modem WAN
  ConnectionTrigger (Manual/AlwaysOn) to obtain a new public IP and lift
  ISP UDP QoS. Supports status / redial / UDP probe / ntfy / watchdog.
endef

define Build/Prepare
	mkdir -p $(PKG_BUILD_DIR)
	# 预编译二进制放在 files/ 下由维护者放入；这里只打包脚本与配置
	$(CP) ./files/* $(PKG_BUILD_DIR)/
endef

define Build/Compile
endef

define Package/lightcat-redial/install
	$(INSTALL_DIR) $(1)/usr/bin
	$(INSTALL_BIN) $(PKG_BUILD_DIR)/lightcat-redial $(1)/usr/bin/
	$(INSTALL_DIR) $(1)/etc/init.d
	$(INSTALL_BIN) $(PKG_BUILD_DIR)/lightcat-watchdog.init $(1)/etc/init.d/lightcat-watchdog
	$(INSTALL_DIR) $(1)/etc/config
	$(INSTALL_CONF) $(PKG_BUILD_DIR)/lightcat-redial.config $(1)/etc/config/lightcat_redial
endef

define Package/lightcat-redial/conffiles
/etc/config/lightcat_redial
endef

$(eval $(call BuildPackage,lightcat-redial))
