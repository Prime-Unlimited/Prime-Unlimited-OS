#!/bin/sh
# Installs the JP24 Control Center UI hook and its activation chain.
#
# Unlike JC11S's install-device.sh, this does NOT touch the SSH bootstrap
# at all (no activate.sh to replace) - JP24's SSH access is a separate,
# already-proven mechanism entirely in devices/jp24/ssh-bootstrap/. This
# script only ever adds activate-jp24.sh, called from a second,
# independent fork in that hook (see alsa-boot-hook.c's
# start_modloader_activation()) that does nothing if the script is
# missing. It does not modify, replace, or depend on the existing hook.
set -eu
HERE=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
PU=/data/prime-unlimited
CACHE='/data/AppDataUser/AIR Music Technology/Engine/.cache/qml'
SSH_ACTIVATE_SOURCE="$HERE/../../../../devices/jp24/ssh-bootstrap/boot-activate.sh"
SSH_ACTIVATE_TARGET=/data/prime4-mod/boot-activate.sh
RUNTIME="$HERE/../runtime-api/build/prime-unlimited-runtime-api"
RUNTIME_START="$HERE/../runtime-api/start.sh"
CATALOG="$HERE/../../../catalog/jp24.json"
CATALOG_SIGNATURE="$HERE/../../../catalog/jp24.sig.json"
CATALOG_TRUST="$HERE/../../../catalog/trust/prime-unlimited-2026-1.json"
UPDATER="$HERE/../../../updater/build/jp24/prime-unlimited-self-updater"
UPDATER_START="$HERE/../updater/start.sh"
MODLOADER_VERSION="$HERE/../../../VERSION.json"
OS_VERSION="$HERE/../../../../VERSION"
OS_VERSION_QML="$HERE/../../../../os/OSVersion.qml"
NATIVE_RUNTIME="$HERE/../../../../os/runtime/build/jp24/libprime-runtime.so.1"
OS_UPDATER="$HERE/../../../../os/updater/build/jp24/prime-os-updater"
OS_UPDATER_START="$HERE/../os-updater/start.sh"
OS_TRUST="$HERE/../../../../os/channel/trust/prime-unlimited-os-1.json"
ENGINE_VERSION_DETECTOR="$HERE/../../jc11s/ui-hook/detect-engine-version.sh"
[ "$(id -u)" = 0 ] || { echo 'run as root' >&2; exit 1; }
grep -q 'JP24' /sys/firmware/devicetree/base/inmusic,product-code 2>/dev/null || {
    echo 'refusing non-JP24 target' >&2; exit 1;
}
[ -s "$HERE/build/libprime-ui-hook.so" ] || { echo 'run PRIME_UI_HOOK_PATCH=1 build-hook.sh first' >&2; exit 1; }
[ -s "$RUNTIME" ] || { echo 'run ../runtime-api/build.sh first' >&2; exit 1; }
[ -s "$RUNTIME_START" ] || { echo 'JP24 runtime API start script is missing' >&2; exit 1; }
[ -s "$SSH_ACTIVATE_SOURCE" ] || { echo 'JP24 systemd SSH activation script is missing' >&2; exit 1; }
[ -s "$CATALOG" ] && [ -s "$CATALOG_SIGNATURE" ] && [ -s "$CATALOG_TRUST" ] || { echo 'signed JP24 catalog bundle missing' >&2; exit 1; }
[ -s "$UPDATER" ] && [ -s "$UPDATER_START" ] && [ -s "$MODLOADER_VERSION" ] || { echo 'build the JP24 self-updater first' >&2; exit 1; }
[ -s "$NATIVE_RUNTIME" ] || { echo 'build the JP24 central runtime first' >&2; exit 1; }
[ -s "$OS_UPDATER" ] && [ -s "$OS_UPDATER_START" ] && [ -s "$OS_TRUST" ] || { echo 'build the JP24 OS updater first' >&2; exit 1; }
[ -s "$ENGINE_VERSION_DETECTOR" ] || { echo 'Engine version detector is missing' >&2; exit 1; }
[ "$(cat "$OS_VERSION")" = "0.0.1" ] || { echo 'Prime Unlimited OS version is missing or invalid' >&2; exit 1; }
grep -q 'version: "0.0.1"' "$OS_VERSION_QML" || { echo 'Prime Unlimited OS QML version is missing or invalid' >&2; exit 1; }
[ -s /usr/Engine/Scripts/runengine ] || { echo 'firmware runengine missing' >&2; exit 1; }
[ "$(wc -c < "$HERE/../../jc11s/ui-hook/ControlCenterTab.qml")" -le 1156 ] || {
    echo 'ControlCenterTab.qml exceeds the verified qrc slot' >&2; exit 1;
}
[ "$(wc -c < "$HERE/../../jc11s/ui-hook/Version.qml")" -le 930 ] || {
    echo 'Version.qml exceeds its guarded replacement size' >&2; exit 1;
}
if [ "${PRESERVE_EXISTING_UI_HOOK:-0}" = 1 ]; then
    [ -s "$PU/lib/libprime-ui-hook.so" ] || { echo 'existing UI hook missing' >&2; exit 1; }
    [ -n "${EXPECTED_UI_HOOK_SHA256:-}" ] || { echo 'expected UI hook hash required' >&2; exit 1; }
    actual_ui_hook_sha256=$(sha256sum "$PU/lib/libprime-ui-hook.so" | awk '{print $1}')
    [ "$actual_ui_hook_sha256" = "$EXPECTED_UI_HOOK_SHA256" ] || { echo 'existing UI hook hash changed' >&2; exit 1; }
fi
if awk '$2 == "/usr/Engine/Scripts/engine" { found=1 } END { exit !found }' /proc/mounts; then
    if ! grep -Fq 'LD_PRELOAD=/data/prime-unlimited/lib/libprime-runtime.so.1:/data/prime-unlimited/lib/libprime-ui-hook.so /usr/Engine/Engine' "$PU/bin/engine-hooked.sh" &&
       ! grep -Fq 'LD_PRELOAD=/data/prime-unlimited/lib/libprime-ui-hook.so /usr/Engine/Engine' "$PU/bin/engine-hooked.sh"; then
        echo 'active engine wrapper has an unknown preload contract' >&2; exit 1;
    fi
fi

mkdir -p "$PU/bin" "$PU/lib" "$PU/logs" "$PU/ui/originals" "$PU/ui/patches" "$PU/os/trust"
mkdir -p "$PU/catalog" "$PU/trust"
chmod 700 "$PU/catalog" "$PU/trust" "$PU/os/trust"

install_atomic() {
    source_file=$1
    target_file=$2
    target_mode=$3
    temporary_file="${target_file}.new.$$"
    cp "$source_file" "$temporary_file"
    chmod "$target_mode" "$temporary_file"
    mv -f "$temporary_file" "$target_file"
}
cp "$CATALOG" "$PU/catalog/catalog.json"
cp "$CATALOG_SIGNATURE" "$PU/catalog/catalog.sig.json"
cp "$CATALOG_TRUST" "$PU/trust/catalog-key.json"
mkdir -p "$PU/updater"
chmod 700 "$PU/updater"
install_atomic "$UPDATER" "$PU/bin/prime-unlimited-self-updater" 0755
install_atomic "$UPDATER_START" "$PU/bin/modloader-updater-start.sh" 0755
cp "$MODLOADER_VERSION" "$PU/updater/version.json"
if ! grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' "$PU/os-version" 2>/dev/null; then
    cp "$OS_VERSION" "$PU/os-version"
    cp "$OS_VERSION_QML" "$PU/os-version.qml"
fi
install_atomic "$NATIVE_RUNTIME" "$PU/lib/libprime-runtime.so.1" 0644
install_atomic "$OS_UPDATER" "$PU/bin/prime-os-updater" 0755
install_atomic "$OS_UPDATER_START" "$PU/bin/prime-os-updater-start.sh" 0755
install_atomic "$OS_TRUST" "$PU/os/trust/os-key.json" 0600
install_atomic "$ENGINE_VERSION_DETECTOR" "$PU/bin/detect-engine-version.sh" 0755
mkdir -p "$(dirname -- "$SSH_ACTIVATE_TARGET")"
cp "$SSH_ACTIVATE_SOURCE" "$SSH_ACTIVATE_TARGET"
if [ "${PRESERVE_EXISTING_UI_HOOK:-0}" = 1 ]; then
    : # Keep the newer, hardware-proven splash hook already on this device.
else
    install_atomic "$HERE/build/libprime-ui-hook.so" "$PU/lib/libprime-ui-hook.so" 0755
fi
install_atomic "$HERE/runengine-hooked.sh" "$PU/bin/runengine-hooked.sh" 0755
# Do not copy through an already active bind mount on an upgrade: that path
# exposes our wrapper rather than the firmware launcher and would make
# runengine.real recursively invoke itself. Preserve the previously captured
# originals when the hook is already mounted.
if awk '$2 == "/usr/Engine/Scripts/runengine" { found=1 } END { exit !found }' /proc/mounts; then
    [ -s "$PU/bin/runengine.real" ] || { echo 'active runengine mount has no saved firmware launcher' >&2; exit 1; }
else
    cp /usr/Engine/Scripts/runengine "$PU/bin/runengine.real"
fi
if awk '$2 == "/usr/Engine/Scripts/engine" { found=1 } END { exit !found }' /proc/mounts; then
    [ -x "$PU/bin/engine-hooked.sh" ] || { echo 'active engine mount has no saved wrapper' >&2; exit 1; }
    if ! grep -Fq 'LD_PRELOAD=/data/prime-unlimited/lib/libprime-runtime.so.1:/data/prime-unlimited/lib/libprime-ui-hook.so /usr/Engine/Engine' "$PU/bin/engine-hooked.sh"; then
        wrapper_next="$PU/bin/engine-hooked.sh.new.$$"
        sed 's#LD_PRELOAD=/data/prime-unlimited/lib/libprime-ui-hook.so /usr/Engine/Engine#LD_PRELOAD=/data/prime-unlimited/lib/libprime-runtime.so.1:/data/prime-unlimited/lib/libprime-ui-hook.so /usr/Engine/Engine#' \
            "$PU/bin/engine-hooked.sh" > "$wrapper_next"
        grep -Fq 'LD_PRELOAD=/data/prime-unlimited/lib/libprime-runtime.so.1:/data/prime-unlimited/lib/libprime-ui-hook.so /usr/Engine/Engine' "$wrapper_next" || {
            rm -f "$wrapper_next"; echo 'engine wrapper preload migration failed' >&2; exit 1;
        }
        chmod 755 "$wrapper_next"
        mv -f "$wrapper_next" "$PU/bin/engine-hooked.sh"
    fi
else
    [ -s /usr/Engine/Scripts/engine ] || { echo 'firmware engine launcher missing' >&2; exit 1; }
    "$HERE/make-engine-wrapper.sh" /usr/Engine/Scripts/engine "$PU/bin/engine-hooked.sh"
fi
cp "$HERE/../../jc11s/ui-hook/ControlCenterTab.qml" "$PU/ui/patches/ControlCenterTab.qml"
cp "$HERE/../../jc11s/ui-hook/Version.qml" "$PU/ui/patches/Version.qml"
cp "$HERE/../../../ui/ModLoader.qml" "$PU/ui/ModLoader.template.qml"
cp "$HERE/../../../ui/OverlayHost.qml" "$PU/ui/OverlayHost.template.qml"
cp "$HERE/../../../ui/ControlCenterTiles.qml" "$PU/ui/ControlCenterTiles.qml"
cp "$HERE/../../../ui/assets/prime_unlimited_mod_loader.svg" "$PU/ui/prime_unlimited_mod_loader.svg"
install_atomic "$HERE/activate-jp24.sh" "$PU/bin/activate-jp24.sh" 0755
install_atomic "$RUNTIME" "$PU/bin/prime-unlimited-runtime-api" 0755
install_atomic "$RUNTIME_START" "$PU/bin/modloader-api-start.sh" 0755
chmod 755 "$SSH_ACTIVATE_TARGET" "$PU/bin/runengine-hooked.sh" "$PU/bin/runengine.real" "$PU/bin/engine-hooked.sh" "$PU/bin/activate-jp24.sh" "$PU/bin/prime-unlimited-runtime-api" "$PU/bin/modloader-api-start.sh" "$PU/bin/prime-os-updater" "$PU/bin/prime-os-updater-start.sh" "$PU/bin/detect-engine-version.sh"
chmod 644 "$PU/lib/libprime-runtime.so.1" "$PU/lib/libprime-ui-hook.so" "$PU/ui/ModLoader.template.qml" "$PU/ui/OverlayHost.template.qml" "$PU/ui/ControlCenterTiles.qml" "$PU/ui/prime_unlimited_mod_loader.svg" "$PU/ui/patches/ControlCenterTab.qml" "$PU/ui/patches/Version.qml" "$PU/os-version" "$PU/os-version.qml"
chmod 600 "$PU/os/trust/os-key.json"
chmod 600 "$PU/catalog/catalog.json" "$PU/catalog/catalog.sig.json" "$PU/trust/catalog-key.json"
chmod 755 "$PU/bin/prime-unlimited-self-updater" "$PU/bin/modloader-updater-start.sh"
chmod 600 "$PU/updater/version.json"

"$PU/bin/activate-jp24.sh" &
[ ! -d "$CACHE" ] || rm -rf "$CACHE"
echo 'installation staged; activation schedules one Engine restart'
echo 'run verify-device.sh after Engine returns'
echo 'SSH is started by a separate systemd unit and should remain reachable across the Engine restart'
