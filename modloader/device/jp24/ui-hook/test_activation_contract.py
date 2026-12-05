import pathlib
import os
import subprocess
import tempfile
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
        self.assertIn("-model JP24 -arch aarch64 -abi gnu -firmware \"$FIRMWARE\"", start)
        self.assertIn("detect-engine-version.sh", start)

    def test_installer_provisions_shared_engine_version_detector(self):
        installer = self.text("install-device.sh")
        self.assertIn("jc11s/ui-hook/detect-engine-version.sh", installer)
        self.assertIn('"$PU/bin/detect-engine-version.sh" 0755', installer)

    def test_runtime_api_uses_detected_engine_version(self):
        start = (HERE.parent / "runtime-api" / "start.sh").read_text(encoding="utf-8")
        self.assertIn("detect-engine-version.sh", start)
        self.assertIn('-firmware "$FIRMWARE"', start)

    def run_start_arguments(self, relative, detector_version=None):
        with tempfile.TemporaryDirectory() as temporary:
            root = pathlib.Path(temporary)
            root.joinpath("bin").mkdir()
            arguments = root / "arguments"
            executable = (
                "prime-os-updater" if relative == "os-updater" else "prime-unlimited-runtime-api"
            )
            program = root / "bin" / executable
            program.write_text(f"#!/bin/sh\nprintf '%s\\n' \"$@\" > {arguments}\n")
            program.chmod(0o755)
            environment = os.environ | {"PU_ROOT": str(root)}
            if detector_version is not None:
                detector = root / "detector"
                detector.write_text(f"#!/bin/sh\nprintf '%s\\n' {detector_version}\n")
                detector.chmod(0o755)
                environment["ENGINE_VERSION_DETECTOR"] = str(detector)
            subprocess.run(
                ["/bin/sh", str(HERE.parent / relative / "start.sh")],
                env=environment,
                check=True,
            )
            return arguments.read_text().splitlines()

    def run_start_script(self, relative, detector_version=None):
        values = self.run_start_arguments(relative, detector_version)
        return values[values.index("-firmware") + 1]

    def test_r24_bridge_falls_back_to_verified_53_without_detector(self):
        self.assertEqual(self.run_start_script("runtime-api"), "5.3.0")
        self.assertEqual(self.run_start_script("os-updater"), "5.3.0")

    def test_r25_detector_forwards_54_to_both_services(self):
        self.assertEqual(self.run_start_script("runtime-api", "5.4.0"), "5.4.0")
        self.assertEqual(self.run_start_script("os-updater", "5.4.0"), "5.4.0")

    def test_jp24_live_import_flags_are_limited_to_54(self):
        for firmware, expected in ((None, False), ("5.3.0", False), ("5.4.0", True)):
            args = self.run_start_arguments("runtime-api", firmware)
            self.assertEqual("-media-import-live" in args, expected)
            self.assertEqual("-media-import-writes" in args, expected)

    def test_verifier_rejects_legacy_audio_interposer(self):
        verify = self.text("verify-device.sh")
        self.assertIn("libprime-runtime.so.1", verify)
        self.assertIn("! grep -Fq '/data/prime-unlimited/lib/libprime-pcm-live.so'", verify)
        self.assertIn("prime-unlimited-runtime-broker.service", verify)


if __name__ == "__main__":
    unittest.main()
