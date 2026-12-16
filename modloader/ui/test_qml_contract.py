import base64
import re
import struct
import unittest
from pathlib import Path


class QmlContractTests(unittest.TestCase):
    def test_catalog_and_lifecycle_api_wiring(self):
        text = Path(__file__).with_name("ModLoader.qml").read_text(encoding="utf-8")
        for endpoint in ("/api/v1/mods", "/api/v1/installed", "/api/v1/transactions", "/api/v1/safety"):
            self.assertIn(endpoint, text)
        for action in ("cache", "stage", "inspect", "install", "update", "rollback", "catalog/sync", "enable", "disable", "uninstall", "safe-mode/enable", "safe-mode/disable"):
            self.assertIn('"%s"' % action, text)
        self.assertIn("Authorization", text)
        self.assertIn("__PRIME_UNLIMITED_AUTH_TOKEN__", text)
        self.assertIn("not in catalog", text)
        self.assertIn("Offline", text)

    def test_install_pipeline_is_verification_ordered(self):
        text = Path(__file__).with_name("ModLoader.qml").read_text(encoding="utf-8")
        positions = [text.index('"%s"' % step, text.index("function installVerified")) for step in ("cache", "stage", "inspect", "install")]
        self.assertEqual(positions, sorted(positions))

    def test_update_pipeline_and_developer_catalog_controls(self):
        text = Path(__file__).with_name("ModLoader.qml").read_text(encoding="utf-8")
        update = text[text.index("function updateVerified"):]
        positions = [update.index('"%s"' % step) for step in ("cache", "stage", "inspect", "update")]
        self.assertEqual(positions, sorted(positions))
        self.assertIn("developerMode", text)
        self.assertIn("deviceEligible", text)
        self.assertIn("isApprovedForDevice", text)
        self.assertIn("Developer preview / not approved", text)
        self.assertIn("SYNC CATALOG", text)
        self.assertIn("updateAvailable", text)
        self.assertIn('"/api/v1/developer-mode/qr.png"', text)
        self.assertIn('"#1f8a4c"', text)
        self.assertNotIn("developerToken", text)
        self.assertIn("longMutation ? 720000 : 30000", text)
        self.assertIn("Change timed out; checking device state", text)

    def test_independent_self_updater_contract(self):
        text = Path(__file__).with_name("ModLoader.qml").read_text(encoding="utf-8")
        self.assertIn("127.0.0.1:8099/api/v1/status", text)
        self.assertIn('updaterMutation(selfUpdate.updateAvailable ? "update" : "check", true)', text)
        self.assertIn('return selfUpdate.updateAvailable ? "UPDATE" : "CHECK UPDATES"', text)
        self.assertIn("updaterMutation", text)
        self.assertIn('updaterMutation("check", true)', text)
        self.assertIn("MODLOADER UPDATE AVAILABLE", text)
        self.assertIn("MODLOADER WIRD AKTUALISIERT", text)
        self.assertIn("UPDATE FEHLGESCHLAGEN", text)
        self.assertIn('selfUpdate.phase || "Update wird vorbereitet..."', text)
        self.assertIn("Gerät nicht ausschalten", text)
        self.assertIn("interval: 500; repeat: true; running: updaterBusy", text)
        self.assertIn('updaterMutation("update", false)', text)
        self.assertIn("restartModLoader()", text)
        self.assertIn("host.active = true", text)

    def test_publish_and_progress_contract(self):
        text = Path(__file__).with_name("ModLoader.qml").read_text(encoding="utf-8")
        self.assertIn('mutation("publish", id', text)
        self.assertIn('"/api/v1/publish-status"', text)
        self.assertIn('modelData.status === "development"', text)
        self.assertIn('publishState.status === "published" && publishState.modId === modelData.id', text)
        self.assertIn('"PUBLISHING..."', text)
        self.assertIn('selfUpdate.progress', text)
        self.assertIn('"Download 0%"', text)
        self.assertIn('"Installation 100%"', text)

    def test_web_access_is_only_offered_for_web_capable_services(self):
        text = Path(__file__).with_name("ModLoader.qml").read_text(encoding="utf-8")
        self.assertIn('modelData.service.capability === "splash-image"', text)
        self.assertIn('text: "WEB ACCESS"', text)
        self.assertIn("function installedMod(id)", text)
        self.assertNotIn("enabled: !busy && installed[modelData.id] &&", text)

    def test_header_order_and_reduced_lifecycle_controls(self):
        text = Path(__file__).with_name("ModLoader.qml").read_text(encoding="utf-8")
        header = text[text.index("id: header") : text.index("id: device")]
        expected = [
            "PRIME UNLIMITED MODLOADER",
            'model: ["AVAILABLE", "INSTALLED", "ACTIVITY"]',
            'developerMode ? "DEV MODE',
            "selfUpdateButtonText()",
            'text: "CLOSE"',
        ]
        positions = [header.index(value) for value in expected]
        self.assertEqual(positions, sorted(positions))
        self.assertNotIn("headerVersion", header)
        device = text[text.index("id: device") : text.index("id: status")]
        self.assertIn('deviceText + "   MODLOADER v" + selfUpdate.installed.version', device)
        self.assertNotIn('text: "LAUNCH"', text)
        self.assertNotIn('text: "RECOVER"', text)
        self.assertNotIn('mutation("launch-set"', text)
        self.assertNotIn('mutation("recover"', text)

    def test_enabled_mod_is_disabled_before_uninstall(self):
        text = Path(__file__).with_name("ModLoader.qml").read_text(encoding="utf-8")
        confirmation = text[text.index("var target = pendingUninstall"):]
        disable_at = confirmation.index('mutation("disable"')
        uninstall_at = confirmation.index('mutation("uninstall"')
        self.assertLess(disable_at, uninstall_at)

    def test_overlay_host_runs_only_on_main_screen(self):
        text = Path(__file__).with_name("OverlayHost.qml").read_text(encoding="utf-8")
        self.assertIn("planckQuickView.isMainScreen", text)
        self.assertIn("model: host.mainScreen ? host.overlays : []", text)

    def test_overlay_host_authorizes_overlay_discovery(self):
        text = Path(__file__).with_name("OverlayHost.qml").read_text(encoding="utf-8")
        refresh = text[text.index("function refresh()") : text.index("Timer {", text.index("function refresh()"))]
        self.assertIn('request.open("GET", "http://127.0.0.1:8098/api/v1/overlays")', refresh)
        self.assertLess(refresh.index("authorized(request)"), refresh.index("request.send()"))

    def test_remote_touch_fx_bridge_status_is_serialization_safe(self):
        text = (Path(__file__).parents[2] / "mods" / "remote-touch-fx" / "src" / "ui" / "RemoteTouchFxBridge.qml").read_text(encoding="utf-8")
        self.assertIn("function sendState()", text)
        self.assertIn("bridgeError", text)
        self.assertIn("effects.push(String(nativeEffects[index]))", text)
        self.assertIn("onTriggered: bridge.sendState()", text)
        self.assertNotIn("JSON.stringify(bridge.stateDocument())", text)
        self.assertIn("property var stateRequest: null", text)
        self.assertIn("if (stateRequest) return", text)
        self.assertIn("bridge.stateRequest = null", text)
        self.assertIn("return xhr", text)
        self.assertIn("opacity: 0", text)
        self.assertIn("enabled: false", text)
        self.assertNotIn("visible: false", text)

    def test_remote_touch_fx_resolves_native_effect_id_after_activation_delay(self):
        text = (Path(__file__).parents[2] / "mods" / "remote-touch-fx" / "src" / "ui" / "RemoteTouchFxBridge.qml").read_text(encoding="utf-8")
        self.assertIn("touchFx.selectEffect(touchFx.fxList[pendingEffectIndex])", text)
        self.assertIn("touchFx.selectEffect(pendingEffectIndex)", text)
        self.assertIn("String(touchFx.loadedEffectName) === pendingEffectName", text)

    def test_usb_copy_device_catalog_id_receives_media_bridge(self):
        text = Path(__file__).with_name("OverlayHost.qml").read_text(encoding="utf-8")
        self.assertIn('id === "usb-copy" || id.indexOf("usb-copy-") === 0', text)
        self.assertIn("if (isUsbCopyOverlay(overlays[i].id))", text)
        self.assertIn("if (host.isUsbCopyOverlay(overlayId) && item)", text)

    def test_control_center_reloads_modloader_after_close(self):
        hook = Path(__file__).parents[1] / "device" / "jc11s" / "ui-hook" / "ControlCenterTab.qml"
        text = hook.read_text(encoding="utf-8")
        self.assertIn('file:///data/prime-unlimited/ui/ControlCenterTiles.qml', text)
        self.assertIn('l.active=false;l.source=""', text)
        self.assertLessEqual(len(text.encode("utf-8")), 1156)

        tiles = Path(__file__).with_name("ControlCenterTiles.qml").read_text(encoding="utf-8")
        self.assertIn('/api/v1/control-center-tiles', tiles)
        self.assertIn('tileComponent.createObject(flow', tiles)
        self.assertIn('data:image/png;base64,', tiles)
        self.assertIn('panelLoader.source = source + "?" + Date.now()', tiles)

        match = re.search(r'data:image/png;base64,([A-Za-z0-9+/=]+)', tiles)
        self.assertIsNotNone(match)
        embedded = base64.b64decode(match.group(1), validate=True)
        artwork = Path(__file__).with_name("assets") / "prime_unlimited_mod_loader.png"
        self.assertEqual(embedded, artwork.read_bytes())
        self.assertEqual(embedded[:8], b"\x89PNG\r\n\x1a\n")
        self.assertEqual(struct.unpack(">II", embedded[16:24]), (256, 104))


    def test_modloader_does_not_own_the_os_about_control(self):
        text = Path(__file__).with_name("ModLoader.qml").read_text(encoding="utf-8")
        self.assertNotIn("AboutExtras.qml", text)
        self.assertNotIn("__PRIME_OS_AUTH_TOKEN__", text)
        self.assertNotIn("id: osAbout", text)

    def test_system_overlay_returns_before_mod_token_use(self):
        text = Path(__file__).with_name("OverlayHost.qml").read_text(encoding="utf-8")
        loaded = text[text.index("onLoaded:"):]
        self.assertLess(loaded.index("modelData.system === true"), loaded.index("host.loadPosition"))
        self.assertLess(loaded.index("modelData.system === true"), loaded.index("host.savePosition"))

    def test_about_version_loader_stays_inside_budget(self):
        qml = Path(__file__).parents[1] / "device" / "jc11s" / "ui-hook" / "Version.qml"
        text = qml.read_text(encoding="utf-8")
        self.assertLessEqual(len(text.encode("utf-8")), 930)
        self.assertNotIn("Engine OS", text)
        self.assertIn("controlCenter.tapSecret()", text)
        self.assertIn("file:///data/prime-unlimited/os-version.qml", text)
        about = qml.with_name("AboutTabContent.qml").read_text(encoding="utf-8")
        self.assertIn("file:///data/prime-unlimited/os/ui/AboutExtras.qml", about)

if __name__ == "__main__":
    unittest.main()
