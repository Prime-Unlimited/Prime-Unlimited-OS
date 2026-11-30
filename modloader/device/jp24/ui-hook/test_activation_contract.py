import pathlib
import unittest


ROOT = pathlib.Path(__file__).resolve().parents[4]
HERE = pathlib.Path(__file__).resolve().parent


class JP24ActivationContract(unittest.TestCase):
    def text(self, name):
        return (HERE / name).read_text(encoding="utf-8")

    def test_engine_preload_is_central_runtime_then_ui_hook(self):
        expected = (
            "/data/prime-unlimited/lib/libprime-runtime.so.1:"
            "/data/prime-unlimited/lib/libprime-ui-hook.so"
        )
        self.assertIn("LD_PRELOAD=" + expected, self.text("runengine-hooked.sh"))
        self.assertIn("LD_PRELOAD=" + expected, self.text("make-engine-wrapper.sh"))
        self.assertNotIn("libprime-pcm-live.so", self.text("runengine-hooked.sh"))

    def test_boot_activation_starts_independent_services(self):
        activation = self.text("activate-jp24.sh")
        for unit in (
            "prime-unlimited-modloader-api",
            "prime-unlimited-modloader-updater",
            "prime-unlimited-os-updater",
            "prime-unlimited-runtime-broker",
        ):
            self.assertIn(unit, activation)
        self.assertIn('$PU/os/current', activation)
        self.assertIn('$PU/os/slots/$SLOT/bin/prime-runtime-broker', activation)

    def test_installer_provisions_jp24_runtime_and_os_updater(self):
        installer = self.text("install-device.sh")
        for required in (
            "os/runtime/build/jp24/libprime-runtime.so.1",
            "os/updater/build/jp24/prime-os-updater",
            "os/channel/trust/prime-unlimited-os-1.json",
            'install_atomic "$NATIVE_RUNTIME" "$PU/lib/libprime-runtime.so.1" 0644',
            'install_atomic "$OS_TRUST" "$PU/os/trust/os-key.json" 0600',
        ):
            self.assertIn(required, installer)

    def test_os_updater_has_exact_jp24_identity(self):
        start = (HERE.parent / "os-updater" / "start.sh").read_text(encoding="utf-8")
        self.assertIn("-listen 127.0.0.1:8100", start)
        self.assertIn("-model JP24 -arch aarch64 -abi gnu -firmware 5.3.0", start)

    def test_verifier_rejects_legacy_audio_interposer(self):
        verify = self.text("verify-device.sh")
        self.assertIn("libprime-runtime.so.1", verify)
        self.assertIn("! grep -Fq '/data/prime-unlimited/lib/libprime-pcm-live.so'", verify)
        self.assertIn("prime-unlimited-runtime-broker.service", verify)


if __name__ == "__main__":
    unittest.main()
