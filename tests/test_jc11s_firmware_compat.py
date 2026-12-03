from pathlib import Path
import os
import subprocess


ROOT = Path(__file__).resolve().parents[1]
UI = ROOT / "modloader/device/jc11s/ui-hook"
OS_UPDATER_START = ROOT / "modloader/device/jc11s/os-updater/start.sh"


ENGINE_53 = """#!/bin/sh
while [ 1 ]
do
\t/usr/bin/az01-ethernet-speed 100
\t/usr/Engine/Engine -d0 -loggerOptions \"Type, Message\"
done
"""

ENGINE_54 = """#!/bin/sh
while [ 1 ]
do
\t# Force eth0 up ourselves before capping the advertised speed
\tip link set eth0 up 2>/dev/null
\t/usr/bin/az01-ethernet-speed 100
\t/usr/Engine/Engine -d0 -loggerOptions \"Type, Message\"
done
"""


def run(script: Path, *args: Path, env=None, check=True):
    return subprocess.run(
        [str(script), *(str(arg) for arg in args)],
        text=True,
        capture_output=True,
        env=env,
        check=check,
    )


def test_wrapper_preserves_53_and_54_firmware_lines(tmp_path):
    for version, source_text in (("5.3.0", ENGINE_53), ("5.4.0", ENGINE_54)):
        source = tmp_path / f"engine-{version}"
        target = tmp_path / f"hooked-{version}"
        runtime = tmp_path / "libprime-runtime.so.1"
        ui_hook = tmp_path / "libprime-ui-hook.so"
        source.write_text(source_text)
        runtime.write_bytes(b"runtime")
        ui_hook.write_bytes(b"ui")

        run(UI / "make-engine-wrapper.sh", source, target, runtime, ui_hook)
        hooked = target.read_text()
        expected = source_text.replace(
            "\t/usr/Engine/Engine -d0",
            f"\tQML_DISABLE_DISK_CACHE=1 LD_PRELOAD={runtime}:{ui_hook} /usr/Engine/Engine -d0",
        )
        assert hooked == expected


def test_wrapper_keeps_legacy_device_working_without_runtime(tmp_path):
    source = tmp_path / "engine"
    target = tmp_path / "hooked"
    ui_hook = tmp_path / "libprime-ui-hook.so"
    source.write_text(ENGINE_54)
    ui_hook.write_bytes(b"ui")

    run(UI / "make-engine-wrapper.sh", source, target, tmp_path / "missing-runtime", ui_hook)
    assert f"LD_PRELOAD={ui_hook} /usr/Engine/Engine -d0" in target.read_text()


def test_wrapper_rejects_ambiguous_launcher_without_overwriting_target(tmp_path):
    source = tmp_path / "engine"
    target = tmp_path / "hooked"
    source.write_text(ENGINE_54 + "\n/usr/Engine/Engine -d0\n")
    target.write_text("known-good\n")

    result = run(UI / "make-engine-wrapper.sh", source, target, check=False)
    assert result.returncode != 0
    assert target.read_text() == "known-good\n"


def test_refresh_never_captures_an_active_bind_mount(tmp_path):
    pu = tmp_path / "pu"
    pu.joinpath("bin").mkdir(parents=True)
    engine = tmp_path / "engine"
    runengine = tmp_path / "runengine"
    mounts = tmp_path / "mounts"
    engine.write_text(ENGINE_54)
    runengine.write_text("#!/bin/sh\n")
    mounts.write_text(f"wrapper {engine} none rw 0 0\n")
    sentinel = pu / "bin/engine-hooked.sh"
    sentinel.write_text("known-good\n")
    env = os.environ | {
        "PU_ROOT": str(pu),
        "ENGINE_LAUNCHER": str(engine),
        "RUNENGINE_LAUNCHER": str(runengine),
        "WRAPPER_GENERATOR": str(UI / "make-engine-wrapper.sh"),
        "MOUNTS_FILE": str(mounts),
    }

    run(UI / "refresh-firmware-launchers.sh", env=env)
    assert sentinel.read_text() == "known-good\n"
    assert not pu.joinpath("bin/runengine.real").exists()


def test_engine_version_detection_accepts_53_and_54_and_rejects_junk(tmp_path):
    version_file = tmp_path / "version"
    env = os.environ | {
        "ENGINE_VERSION_FILE": str(version_file),
        "ENGINE_VERSION_WAIT_SECONDS": "0",
    }
    for version in ("5.3.0", "5.4.0"):
        version_file.write_text('{\n  "ProductCode": "JC11S",\n  "Version": "' + version + '"\n}\n')
        assert run(UI / "detect-engine-version.sh", env=env).stdout.strip() == version
    version_file.write_text("5.4.0; touch /tmp/nope\n")
    assert run(UI / "detect-engine-version.sh", env=env, check=False).returncode != 0


def test_os_updater_uses_detected_engine_version(tmp_path):
    root = tmp_path / "prime-unlimited"
    root.joinpath("bin").mkdir(parents=True)
    args_file = tmp_path / "updater-args"
    detector = tmp_path / "detect-engine-version.sh"
    detector.write_text("#!/bin/sh\nprintf '%s\\n' 5.4.0\n")
    detector.chmod(0o755)
    updater = root / "bin/prime-os-updater"
    updater.write_text(f"#!/bin/sh\nprintf '%s\\n' \"$@\" > {args_file}\n")
    updater.chmod(0o755)

    run(
        OS_UPDATER_START,
        env=os.environ
        | {"PU_ROOT": str(root), "ENGINE_VERSION_DETECTOR": str(detector)},
    )
    args = args_file.read_text().splitlines()
    assert args[args.index("-firmware") + 1] == "5.4.0"
