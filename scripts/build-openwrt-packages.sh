#!/usr/bin/env bash
# scripts/build-openwrt-packages.sh —— 一次产出 OpenWrt 两种安装包：.ipk + .apk
#
#   .ipk  → opkg install（OpenWrt ≤ 24.10，opkg + ipk）
#   .apk  → apk add      （OpenWrt ≥ 25.12，apk-tools v3 + APK v3）
#
# 两个包都打（LuCI 插件 noarch）：
#   lightcat-redial            CLI + procd 守护 + UCI 配置（deploy/lightcat-redial/）
#   luci-app-lightcat-redial   LuCI 界面（deploy/luci-app-lightcat-redial/）
#
# 用法：
#   scripts/build-openwrt-packages.sh                       # 用 deploy/…/files/lightcat-redial
#   scripts/build-openwrt-packages.sh -a aarch64_cortex-a53 # 指定 OpenWrt 架构名
#   scripts/build-openwrt-packages.sh --goarch arm64        # 没有现成二进制时现场交叉编译
#   scripts/build-openwrt-packages.sh -b /path/to/bin -a mipsel_24kc
#
# 产物（默认 dist/openwrt/）：
#   lightcat-redial_<ver>-r<n>_<arch>.ipk    例：lightcat-redial_1.8.0-r1_aarch64_cortex-a53.ipk
#   lightcat-redial-<ver>-r<n>[_<arch>].apk  例：lightcat-redial-1.8.0-r1_aarch64_cortex-a53.apk
#   luci-app-lightcat-redial_<ver>-r<n>_all.ipk / …-<ver>-r<n>.apk
#
# 为什么 .apk 必须走 apk mkpkg：APK v3 是 ADB 二进制格式（不是 tar），
# 只能由 apk-tools 3.x 的 mkpkg 产出。本机有 `apk` 就直接用；
# 没有则借 Docker 跑 alpine:3.23 里的 apk-tools 3.0。
#
# 架构字段差异（同一份二进制，两种包写的不一样）：
#   .ipk  无架构 → Architecture: all      ；有架构 → aarch64_cortex-a53 等
#   .apk  无架构 → arch: noarch          ；有架构 → 同 OpenWrt 架构名
#   写 all/noarch 时二进制仍是你交叉编译的那个，务必与目标机 CPU 对上。
set -euo pipefail

SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
SCRIPT="$SCRIPT_DIR/$(basename "$0")"
ROOT=$(cd "$SCRIPT_DIR/.." && pwd)
cd "$ROOT"

PKG_NAME=lightcat-redial
DEPLOY_DIR="$ROOT/deploy"
FILES_DIR="$DEPLOY_DIR/$PKG_NAME/files"

BINARY=""
ARCH=""
GOARCH=""
VERSION=""
RELEASE=1
OUTDIR="$ROOT/dist/openwrt"

usage() {
  sed -n '2,29p' "$SCRIPT" | sed 's/^# \{0,1\}//'
  exit "${1:-0}"
}

while [ $# -gt 0 ]; do
  case "$1" in
    -b|--binary)  BINARY=$2; shift 2 ;;
    -a|--arch)    ARCH=$2;   shift 2 ;;
    --goarch)     GOARCH=$2; shift 2 ;;
    -v|--version) VERSION=$2; shift 2 ;;
    -r|--release) RELEASE=$2; shift 2 ;;
    -o|--outdir)  OUTDIR=$2; shift 2 ;;
    -h|--help)    usage 0 ;;
    *) echo "未知参数：$1" >&2; usage 1 ;;
  esac
done

# ── 版本号：默认从 internal/web/web.go 的 const Version 读 ──
if [ -z "$VERSION" ]; then
  VERSION=$(sed -n 's/.*const Version = "\([^"]*\)".*/\1/p' "$ROOT/internal/web/web.go" | head -1)
fi
if [ -z "$VERSION" ]; then
  echo "读不到版本号，请用 -v 指定（如 -v 1.8.0）" >&2
  exit 1
fi
PKG_VER="${VERSION}-r${RELEASE}"

# ── 二进制：指定 -b，或 --goarch 现场编，或用 files/ 里现成的 ──
STAGE=$(mktemp -d)
trap 'rm -rf "$STAGE"' EXIT

if [ -n "$BINARY" ]; then
  [ -f "$BINARY" ] || { echo "二进制不存在：$BINARY" >&2; exit 1; }
  BIN_PATH=$BINARY
elif [ -n "$GOARCH" ]; then
  BIN_PATH="$STAGE/$PKG_NAME"
  echo "== 交叉编译 lightcat-redial（GOARCH=${GOARCH}）"
  if command -v go >/dev/null 2>&1; then
    GO=go
  elif [ -x "$HOME/.local/go/bin/go" ]; then
    GO=$HOME/.local/go/bin/go
  else
    echo "找不到 go，请先装 Go 或用 -b 指定现成二进制" >&2
    exit 1
  fi
  # GOARM 只在 GOARCH=arm 时被 Go 看，其它架构设了也无害。
  # 32 位 arm 路由器常见是 ARMv7，默认 GOARM=5 太保守，这里给 7。
  (cd "$ROOT" && env GOWORK=off CGO_ENABLED=0 GOOS=linux GOARCH="$GOARCH" \
      GOARM="${GOARM:-7}" \
    "$GO" build -trimpath -ldflags "-s -w" -o "$BIN_PATH" ./cmd/lightcat)
else
  BIN_PATH="$FILES_DIR/$PKG_NAME"
  if [ ! -f "$BIN_PATH" ] || grep -q 'PLACEHOLDER' "$BIN_PATH" 2>/dev/null; then
    echo "deploy/$PKG_NAME/files/$PKG_NAME 还是占位文件。请先交叉编译放入，或用 --goarch 现场编：" >&2
    echo "  ${SCRIPT} --goarch arm64 -a aarch64_cortex-a53" >&2
    echo "  ${SCRIPT} --goarch arm    -a arm_cortex-a7_neon-vfpv4" >&2
    exit 1
  fi
fi

# ── 架构名：-a 指定；否则从二进制猜一个粗粒度的，猜不出用 noarch ──
detect_arch() {
  local desc
  desc=$(file -b "$1" 2>/dev/null || true)
  case "$desc" in
    *aarch64*|*ARM\ aarch64*) echo "aarch64_generic" ;;
    *x86-64*|*x86_64*)        echo "x86_64" ;;
    *MIPS*little*|*mipsel*)   echo "mipsel_24kc" ;;
    *MIPS*)                   echo "mips_24kc" ;;
    *ARM*|*arm*)              echo "arm_cortex-a7_neon-vfpv4" ;;
    *)                        echo "" ;;
  esac
}

if [ -z "$ARCH" ]; then
  ARCH=$(detect_arch "$BIN_PATH" || true)
  if [ -n "$ARCH" ]; then
    echo "· 从二进制猜到 OpenWrt 架构：${ARCH}（要精确到 SoC 请用 -a，如 aarch64_cortex-a53）"
  else
    ARCH=noarch
    echo "· 猜不出架构，按 $ARCH 打包（二进制仍需与目标 CPU 对上）"
  fi
fi

# 两种格式的“无架构”叫法不同
case "$ARCH" in
  all|noarch) IPK_ARCH=all;     APK_ARCH=noarch ;;
  *)          IPK_ARCH=$ARCH;   APK_ARCH=$ARCH   ;;
esac

echo "== 打包 $PKG_NAME ${PKG_VER}（arch=${ARCH}，二进制 $(du -h "$BIN_PATH" | cut -f1)）"

# ── 包元数据（每个包打之前设好，build_ipk / build_apk 按它生成）──
#   P_NAME / P_VER / P_DESC / P_LONG_DESC / P_DEPENDS / P_TITLE / P_SECTION
#   P_ARCH_IPK / P_ARCH_APK / P_CONFFILES（可空）/ P_FILL_FN（装文件树的函数名）
P_NAME="" P_VER="" P_DESC="" P_LONG_DESC="" P_DEPENDS="" P_TITLE="" P_SECTION=""
P_ARCH_IPK="" P_ARCH_APK="" P_CONFFILES="" P_FILL_FN=""

# ── CLI 包的文件布局（与 deploy/lightcat-redial/Makefile 的 install 一致）──
fill_cli_tree() {
  local tree=$1
  mkdir -p "$tree/usr/bin" "$tree/etc/init.d" "$tree/etc/config"
  cp "$BIN_PATH" "$tree/usr/bin/$PKG_NAME"
  chmod 755 "$tree/usr/bin/$PKG_NAME"
  cp "$FILES_DIR/lightcat-watchdog.init" "$tree/etc/init.d/lightcat-watchdog"
  chmod 755 "$tree/etc/init.d/lightcat-watchdog"
  cp "$FILES_DIR/lightcat-redial.config" "$tree/etc/config/lightcat_redial"
  chmod 644 "$tree/etc/config/lightcat_redial"
}

# ── LuCI 插件包的文件布局（htdocs → /www/，root/ → /）──
LUCI_DIR="$DEPLOY_DIR/luci-app-lightcat-redial"
fill_luci_tree() {
  local tree=$1
  if [ ! -d "$LUCI_DIR/htdocs" ]; then
    echo "缺 $LUCI_DIR/htdocs（LuCI 视图），没法打包 LuCI 插件" >&2
    return 1
  fi
  mkdir -p "$tree/www"
  cp -R "$LUCI_DIR/htdocs/." "$tree/www/"
  if [ -d "$LUCI_DIR/root" ]; then
    cp -R "$LUCI_DIR/root/." "$tree/"
  fi
}

DESC="LightCat modem redial CLI (change public IP / lift UDP QoS)"
LONG_DESC="Command-line redial helper from LightCat: toggle Huawei modem WAN
 ConnectionTrigger (Manual/AlwaysOn) to obtain a new public IP and lift
 ISP UDP QoS. Supports status / redial / UDP probe / ntfy / watchdog."

# ── 1) IPK：ar(debian-binary + control.tar.gz + data.tar.gz) ──
# 全程用 Python 标准库写 tar.gz 与 ar —— macOS 的 ar 会吞非 Mach-O 成员、
# tar 会塞 ._* AppleDouble 垃圾，两者都靠不住。格式本身很稳定（Debian 系）。
build_ipk() {
  local ipk_out=$1
  local work=$STAGE/ipk
  rm -rf "$work"
  mkdir -p "$work/root"

  "$P_FILL_FN" "$work/root"

  local installed_size
  installed_size=$(du -sk "$work/root" | cut -f1)
  installed_size=$((installed_size * 1024))

  cat > "$work/control" <<EOF
Package: $P_NAME
Version: $P_VER
Depends: $P_DEPENDS
Architecture: $P_ARCH_IPK
Installed-Size: $installed_size
Section: $P_SECTION
Priority: optional
Maintainer: LightCat
Title: $P_TITLE
Description: $P_DESC
$P_LONG_DESC
EOF
  if [ -n "$P_CONFFILES" ]; then
    printf '%s\n' "$P_CONFFILES" > "$work/conffiles"
  else
    : > "$work/conffiles"
  fi

  if command -v python3 >/dev/null 2>&1; then
    PY=python3
  elif [ -n "${MIMO_PYTHON:-}" ] && [ -x "$MIMO_PYTHON" ]; then
    PY=$MIMO_PYTHON
  else
    echo "造 .ipk 需要 python3（写 tar/ar 归档），没找到" >&2
    return 1
  fi

  "$PY" - "$ipk_out" "$work" <<'PYIPK'
import io, os, sys, tarfile

out, work = sys.argv[1], sys.argv[2]

def tgz(members, src_dir):
    """members: [(arcname, path)]，产出 tar.gz 字节（成员带 ./ 前缀，owner=root）"""
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w:gz", format=tarfile.GNU_FORMAT) as tf:
        for arcname, path in members:
            ti = tf.gettarinfo(path, arcname="./" + arcname.lstrip("./"))
            ti.uid = ti.gid = 0
            ti.uname = ti.gname = "root"
            if ti.isreg():
                with open(path, "rb") as f:
                    tf.addfile(ti, f)
            else:
                tf.addfile(ti)
    return buf.getvalue()

root = os.path.join(work, "root")
data_members = []
for dirpath, _dirnames, filenames in os.walk(root):
    for fn in filenames:
        if fn.startswith("._"):            # 跳过 AppleDouble
            continue
        p = os.path.join(dirpath, fn)
        arc = os.path.relpath(p, root)
        data_members.append((arc, p))

data_tgz = tgz(data_members, root)
control_tgz = tgz(
    [("control", os.path.join(work, "control")),
     ("conffiles", os.path.join(work, "conffiles"))],
    work,
)

def ar_member(name, blob):
    hdr = (
        (name + "/").ljust(16).encode()      # GNU 风格：名字以 / 结尾
        + b"0".ljust(12)                     # mtime
        + b"0".ljust(6)                      # uid
        + b"0".ljust(6)                      # gid
        + b"644".ljust(8)                    # mode（八进制）
        + str(len(blob)).encode().ljust(10)
        + b"`\n"
    )
    pad = b"\n" if len(blob) % 2 else b""    # ar 成员按偶数字节对齐
    return hdr + blob + pad

with open(out, "wb") as f:
    f.write(b"!<arch>\n")
    f.write(ar_member("debian-binary", b"2.0\n"))
    f.write(ar_member("control.tar.gz", control_tgz))
    f.write(ar_member("data.tar.gz", data_tgz))
PYIPK
  echo "   → $ipk_out"
}

# ── 2) APK：apk mkpkg 产 APK v3（ADB 二进制格式）──
# 本机有 apk-tools 3.x 直接用；否则借 alpine:3.23 的 Docker 镜像。
build_apk() {
  local apk_out=$1
  local work=$STAGE/apk
  rm -rf "$work"
  mkdir -p "$work/root"
  "$P_FILL_FN" "$work/root"

  # 注意：--info depends: 只保留最后一次（apk mkpkg 的限制），依赖单个包才适合
  local info_args=(
    --info "name:$P_NAME"
    --info "version:$P_VER"
    --info "description:$P_DESC"
    --info "arch:$P_ARCH_APK"
    --info "license:MIT"
    --info "origin:$P_NAME"
    --info "maintainer:LightCat"
    --info "url:https://github.com/zy84338719/lightcat"
    --info "depends:$P_DEPENDS"
    --info "provides:$P_NAME-any"
  )

  local files_root=$work/root
  local out_path=$apk_out
  local run_mkpkg
  if command -v apk >/dev/null 2>&1 && apk mkpkg --help >/dev/null 2>&1; then
    run_mkpkg=(apk mkpkg)
  elif command -v docker >/dev/null 2>&1; then
    echo "   （本机无 apk-tools 3.x，借 Docker alpine:3.23 打 .apk）"
    # 挂载输出**目录**：直接挂单个文件时，Docker 会把尚不存在的文件建成目录
    run_mkpkg=(docker run --rm -v "$work:/work" -v "$(dirname "$apk_out"):/out" alpine:3.23 apk mkpkg)
    files_root=/work/root
    out_path="/out/$(basename "$apk_out")"
  else
    echo "✗ 造 .apk 需要 apk-tools 3.x（apk mkpkg）或 Docker，两样都没有" >&2
    echo "  装 apk-tools：alpine 下 apk add apk-tools；或装 Docker 后重试" >&2
    return 1
  fi

  "${run_mkpkg[@]}" --files "$files_root" "${info_args[@]}" --output "$out_path"
  echo "   → $apk_out"
}

mkdir -p "$OUTDIR"

# build_pkg 按当前 P_* 元数据打一个包（ipk + apk），产物名带返回前缀。
build_pkg() {
  local ipk_out="$OUTDIR/${P_NAME}_${P_VER}_${P_ARCH_IPK}.ipk"
  # APK 文件名按 OpenWrt 惯例本不带架构；多架构同打到 dist/ 会互相覆盖，
  # 所以有架构时仍拼上（opkg/apk 装本地文件时文件名不参与解析，无影响）。
  local apk_out
  case "$P_ARCH_APK" in
    noarch) apk_out="$OUTDIR/${P_NAME}-${P_VER}.apk" ;;
    *)      apk_out="$OUTDIR/${P_NAME}-${P_VER}_${P_ARCH_APK}.apk" ;;
  esac
  rm -rf "$ipk_out" "$apk_out"
  build_ipk "$ipk_out"
  build_apk "$apk_out"
  BUILT_PKGS="$BUILT_PKGS $ipk_out $apk_out"
}
BUILT_PKGS=""

# ── 1) CLI 包（含二进制，按目标架构）──
P_NAME="$PKG_NAME" P_VER="$PKG_VER"
P_DESC="$DESC" P_LONG_DESC="$LONG_DESC"
P_DEPENDS="libc" P_TITLE="LightCat modem redial CLI" P_SECTION="net"
P_ARCH_IPK="$IPK_ARCH" P_ARCH_APK="$APK_ARCH"
P_CONFFILES="/etc/config/lightcat_redial" P_FILL_FN="fill_cli_tree"
echo
echo "== 包 1/2：${P_NAME}（CLI，${ARCH}）"
build_pkg

# ── 2) LuCI 插件包（纯 JS/JSON，noarch）──
P_NAME="luci-app-lightcat-redial" P_VER="$PKG_VER"
P_DESC="LuCI support for LightCat redial housekeeper"
P_LONG_DESC="LuCI web interface for the LightCat redial housekeeper:
 status cards, manual redial, cron / UDP QoS monitoring config,
 Ntfy notifications, QoS dashboard and one-click upgrade."
P_DEPENDS="lightcat-redial" P_TITLE="LuCI Support for LightCat Redial" P_SECTION="luci"
P_ARCH_IPK="all" P_ARCH_APK="noarch"
P_CONFFILES="" P_FILL_FN="fill_luci_tree"
echo
echo "== 包 2/2：${P_NAME}（LuCI，noarch）"
if [ -d "$LUCI_DIR/htdocs" ]; then
  build_pkg
else
  echo "   （跳过：$LUCI_DIR 还没建好）"
fi

echo
echo "== 完成（${OUTDIR}）"
# shellcheck disable=SC2086
ls -la $BUILT_PKGS
echo
echo "安装（两个包都装，LuCI 界面才完整）："
echo "  # OpenWrt ≤ 24.10（opkg）"
echo "  opkg install ${PKG_NAME}_${PKG_VER}_${IPK_ARCH}.ipk luci-app-lightcat-redial_${PKG_VER}_all.ipk"
echo "  # OpenWrt ≥ 25.12（apk）"
echo "  apk add --allow-untrusted ${PKG_NAME}-${PKG_VER}_${APK_ARCH}.apk luci-app-lightcat-redial-${PKG_VER}.apk"
