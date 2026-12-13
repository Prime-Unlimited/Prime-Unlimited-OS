#!/usr/bin/env python3
"""Guarded JP24 TrackDeck trial; optional Deck 4 Line In tone probe."""

import argparse
import hashlib
import os
from pathlib import Path
import re
import statistics
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
LAUNCHER = "/usr/Engine/Scripts/engine"
LINK = "/data/prime-unlimited/bin/engine-hooked.sh"
ENGINE = "/usr/Engine/Engine"
TRIAL = "/data/prime-unlimited/prime-link-render-trial"
WRAPPER = "/usr/Engine/Scripts/runengine"
WRAPPER_REAL = "/data/prime-unlimited/bin/runengine.real"
DROPIN_DIR = "/run/systemd/system/engine.service.d"
DROPIN = DROPIN_DIR + "/zz-prime-link-render-trial.conf"
SHM = "/prime-link-deck-trial"
PROBE_SHM = "/prime-link-probe-render"
OUTPUT_SHM = "/prime-link-output-render"
TIMER = "prime-link-render-restore"
STEM_UNIT = "prime-link-stem-trial"
STEM_RING = "/dev/shm/prime-link-local-stem"
METER_UNIT = "prime-link-stem-meter-trial"
METER_LOG = "/data/prime-unlimited/prime-link-stem-last-measurements.log"
LAUNCHERS = {
    "f76856afc9b380d75c0fbafffb3e44a94badc52ff6c9ce33be35363ccc11137d":
        "LD_PRELOAD=/data/prime-unlimited/lib/libprime-ui-hook.so",
    "76ee552f40dc056d0364628a32bc3a3f68d42010f6c985111a3f1a8997662b2e":
        "LD_PRELOAD=/data/prime-unlimited/lib/libprime-runtime.so.1:/data/prime-unlimited/lib/libprime-ui-hook.so",
}
RUNTIME_SHA = "3bb2581573594ed8b775202634325d3cfcbdbbb865d52e96f071eec7690a7c03"
WRAPPER_SHA = "25067b79d71607e256dc60f7bb93a8f945ae383e0a0633fb21612750c13352d2"
WRAPPER_REAL_SHA = "101e3ed16cf2644bca892f1522bc003fb00f4da8d326e1d8d71b13a36a456cfc"
UI_DROPIN_SHA = "dd99ad647898fca48105e022fc411635c477e3b36a7c98d6100cd615e06a4cac"
ENGINE_SHA = "63dc843feb6738d463eb68a62c9f1bd2cd86dcb562fcaa77a4fef607fefdf0ed"
ENGINE_SHA_MIXER_NEW = "15962b58e8772b8f664dde1a532af54a627a4711b3a6802e1d5481dd11494903"


def sha(data):
    return hashlib.sha256(data).hexdigest()


def transformed(original, preload_line, line_in_probe=False,
                observer_target="track-deck", pcm_capture=False):
    text = original.decode("utf-8")
    lines = text.splitlines(keepends=True)
    matches = [i for i, line in enumerate(lines) if preload_line in line and ENGINE in line]
    if len(matches) != 1 or "prime-link-render-trial" in text:
        raise RuntimeError("launcher differs from the reviewed original")
    index = matches[0]
    line = lines[index]
    preload = TRIAL + "/libprime-link-deck-observer.so:"
    environment = ("PRIME_LINK_DECK_SHM=" + SHM + " " +
                   "PRIME_LINK_OBSERVER_TARGET=" + observer_target + " ")
    if pcm_capture:
        if observer_target != "mixer-channel":
            raise RuntimeError("PCM capture requires the mixer-channel observer")
        environment += "PRIME_LINK_OBSERVER_PCM_CAPTURE=1 "
    if line_in_probe:
        preload += TRIAL + "/libprime-link-probe.so:" + TRIAL + "/libprime-link-output.so:"
        environment += ("PRIME_LINK_PROBE_SHM=" + PROBE_SHM + " " +
                        "PRIME_LINK_TAP_SHM=" + OUTPUT_SHM + " ")
    observed = line.replace(preload_line, environment + "LD_PRELOAD=" + preload +
                            preload_line.removeprefix("LD_PRELOAD="))
    lines[index] = observed
    return "".join(lines).encode()


def redirected_starters(wrapper, real):
    wrapper_text = wrapper.decode("utf-8")
    original_exec = 'exec /data/prime-unlimited/bin/runengine.real "$@"'
    if wrapper_text.count(original_exec) != 1:
        raise RuntimeError("Engine wrapper differs from the reviewed original")
    redirected_wrapper = wrapper_text.replace(original_exec,
                                                'exec ' + TRIAL + '/runengine.real "$@"')
    real_text = real.decode("utf-8")
    original_launch = 'LD_LIBRARY_PATH=/usr/qt/lib /usr/Engine/Scripts/engine $APPNAME &'
    if real_text.count(original_launch) != 1:
        raise RuntimeError("Engine starter differs from the reviewed original")
    redirected_real = real_text.replace(original_launch,
                                         'LD_LIBRARY_PATH=/usr/qt/lib ' + TRIAL + '/modified $APPNAME &')
    return redirected_wrapper.encode(), redirected_real.encode()


def parse_channel_meter(output):
    lines = output.decode().splitlines()
    if not lines:
        raise RuntimeError("empty observer meter output")
    header = re.fullmatch(r"generation=(\d+) calls=\d+ channels=2 frames=256", lines[0])
    if header is None:
        raise RuntimeError("unexpected observer meter header")
    channels = {}
    for line in lines[1:]:
        match = re.match(r"instance=(\d+) address=(0x[0-9a-f]+) calls=(\d+) peak_ppm=(\d+)\b", line)
        if match is None:
            raise RuntimeError("unexpected observer meter row")
        slot = int(match[1])
        if slot in channels or not 1 <= slot <= 4:
            raise RuntimeError("unexpected channel slot")
        channels[slot] = (int(match[2], 16), int(match[3]), int(match[4]))
    if len(channels) != 4:
        raise RuntimeError("exactly four channels required")
    return int(header[1]), tuple(channels[i] for i in range(1, 5))


def pilot_candidate(off, on):
    selected = None
    for index, (quiet, pilot) in enumerate(zip(off, on)):
        if quiet > 2000:
            raise RuntimeError("local deck not silent during calibration")
        rise = max(0, pilot - quiet)
        if rise >= 10000 and pilot >= 15000:
            if selected is not None:
                raise RuntimeError("pilot detected on multiple channels")
            selected = index
        elif rise > 1000:
            raise RuntimeError("pilot leaked into another channel")
    if selected is None:
        raise RuntimeError("Deck 4 pilot not detected")
    return selected


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=("check", "start", "status", "select", "measure", "calibrate", "stem", "stem-measure", "stem-record", "stem-log", "stop"))
    parser.add_argument("--device", required=True)
    parser.add_argument("--ssh-port", type=int, default=2222)
    parser.add_argument("--identity-file", type=Path,
                        help="SSH private-key path when the default identities are not accepted")
    parser.add_argument("--line-in-probe", action="store_true")
    parser.add_argument("--pcm-capture", action="store_true",
                        help="opt-in bounded PCM ring for an isolated observer trial")
    parser.add_argument("--observer-target", choices=("track-deck", "mixer-channel"),
                        default="track-deck")
    parser.add_argument("--pair", type=int, choices=(0, 1, 2, 3))
    args = parser.parse_args()
    ssh_base = ["ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=6"]
    if args.identity_file is not None:
        ssh_base += ["-o", "IdentitiesOnly=yes", "-i", str(args.identity_file)]
    ssh_base += ["-p", str(args.ssh_port), "root@" + args.device]

    def ssh(command, data=None, timeout=20):
        result = subprocess.run(ssh_base + [command], input=data,
                                capture_output=True, timeout=timeout)
        if result.returncode:
            raise RuntimeError("JP24 command failed: " +
                               result.stderr.decode(errors="replace")[-500:])
        return result.stdout

    if args.action in ("check", "start"):
        original = ssh("cat " + LAUNCHER)
        baseline_sha = sha(original)
        if baseline_sha not in LAUNCHERS:
            raise RuntimeError("Engine launcher SHA-256 changed")
        if baseline_sha != next(iter(LAUNCHERS)) and ssh(
                "sha256sum /data/prime-unlimited/lib/libprime-runtime.so.1"
        ).decode().split()[0] != RUNTIME_SHA:
            raise RuntimeError("Prime runtime library SHA-256 changed")
        engine_sha = ssh("sha256sum " + ENGINE).decode().split()[0]
        if engine_sha != ENGINE_SHA and not (
                args.observer_target == "mixer-channel" and
                engine_sha == ENGINE_SHA_MIXER_NEW):
            raise RuntimeError("Engine ELF SHA-256 unsupported for this observer target")
        modified = transformed(original, LAUNCHERS[baseline_sha],
                               args.line_in_probe, args.observer_target,
                               args.pcm_capture)
        ssh("sh -n", modified)
        wrapper = ssh("cat " + WRAPPER)
        real = ssh("cat " + WRAPPER_REAL)
        if sha(wrapper) != WRAPPER_SHA or sha(real) != WRAPPER_REAL_SHA:
            raise RuntimeError("Engine starter SHA-256 changed")
        if ssh("sha256sum " + DROPIN_DIR + "/99-prime-ui.conf").decode().split()[0] != UI_DROPIN_SHA:
            raise RuntimeError("Prime UI service drop-in changed")
        redirected_wrapper, redirected_real = redirected_starters(wrapper, real)
        ssh("sh -n", redirected_wrapper)
        ssh("sh -n", redirected_real)
        inodes = ssh("stat -c '%i' " + LAUNCHER + " " + LINK).decode().split()
        if len(inodes) != 2 or inodes[0] != inodes[1]:
            raise RuntimeError("Engine launcher hard link changed")
        if ssh("test -e " + TRIAL + " && echo exists || true").strip():
            raise RuntimeError("render trial already exists")
        if ssh("test -e " + DROPIN + " && echo exists || true").strip():
            raise RuntimeError("render service drop-in already exists")
        if ssh("test -e /dev/shm/" + SHM[1:] + " && echo exists || true").strip():
            raise RuntimeError("render observer ring already exists")
        if args.line_in_probe and ssh("test -e /dev/shm/" + PROBE_SHM[1:] +
                                      " && echo exists || true").strip():
            raise RuntimeError("line-in probe control already exists")
        if args.line_in_probe and ssh("test -e /dev/shm/" + OUTPUT_SHM[1:] +
                                      " && echo exists || true").strip():
            raise RuntimeError("output tap ring already exists")
        if args.pcm_capture and ssh("test -e " + STEM_RING +
                                    " && echo exists || true").strip():
            raise RuntimeError("local stem ring already exists")
        if ssh("systemctl is-active engine.service").strip() != b"active":
            raise RuntimeError("Engine is not active")
        if args.action == "check":
            print("preflight ok: Engine and launcher hashes, hard link, service, trial path")
            print("reviewed temporary launcher SHA-256:", sha(modified))
            return

        with tempfile.TemporaryDirectory(prefix="prime-link-render-build-") as temporary:
            output = Path(temporary)
            env = dict(os.environ, ZIG_LOCAL_CACHE_DIR=str(output / "zig-cache"),
                       ZIG_GLOBAL_CACHE_DIR=str(output / "zig-cache"))
            source = ROOT / "src/audio"
            recipes = [
                ("libprime-link-deck-observer.so", "deck_render_observer.c",
                 ["-shared", "-fPIC", "-ldl", "-lrt"]),
                ("deck-render-observer-meter", "deck_render_observer_meter.c", ["-lrt"]),
            ]
            if args.pcm_capture:
                recipes.append(("deck-render-pcm-meter", "deck_render_pcm_meter.c",
                                ["deck_render_observer.c", "-ldl", "-lrt", "-lm"]))
                recipes.append(("observer-stem-meter", "observer_stem_meter.c",
                                ["observer_stem.c", "channel_calibration.c",
                                 "local_stem.c", "deck_render_observer.c",
                                 "-ldl", "-lrt", "-lm"]))
                recipes.append(("local-stem-producer", "local_stem_producer.c",
                                ["local_stem_ring.c", "observer_stem.c",
                                 "channel_calibration.c", "local_stem.c",
                                 "deck_render_observer.c", "-ldl", "-lrt", "-lm"]))
                recipes.append(("local-stem-ring-meter", "local_stem_ring_meter.c",
                                ["-lrt", "-lm"]))
            if args.line_in_probe:
                recipes.extend([
                    ("libprime-link-probe.so", "input_probe.c",
                     ["-shared", "-fPIC", "-ldl", "-lrt"]),
                    ("libprime-link-output.so", "output_tap.c",
                     ["-shared", "-fPIC", "-ldl", "-lrt"]),
                    ("probe-select", "probe_select.c", ["-lrt"]),
                ])
            for name, code, options in recipes:
                extra_sources = [str(source / item) for item in options if item.endswith(".c")]
                linker_options = [item for item in options if not item.endswith(".c")]
                subprocess.run(["zig", "cc", "-target", "aarch64-linux-gnu", "-O2",
                                "-Wall", "-Wextra", "-Werror", "-o", str(output / name),
                                str(source / code)] + extra_sources + linker_options,
                               check=True, env=env, timeout=90)
            if args.line_in_probe:
                subprocess.run(["go", "build", "-trimpath", "-o", str(output / "tonemeter"),
                                "./cmd/tonemeter"], cwd=ROOT / "src/peer", check=True,
                               timeout=90, env=dict(os.environ, GOOS="linux", GOARCH="arm64",
                                                    CGO_ENABLED="0", GOCACHE=str(output / "go-cache")))
            restore = ("#!/bin/sh\nset -eu\n"
                       "test \"$(sha256sum " + TRIAL + "/original | cut -d' ' -f1)\" = " + baseline_sha + "\n"
                       "test \"$(sha256sum " + LAUNCHER + " | cut -d' ' -f1)\" = " + baseline_sha + "\n"
                       "systemctl stop " + METER_UNIT + ".service 2>/dev/null || true\n"
                       "systemctl reset-failed " + METER_UNIT + ".service 2>/dev/null || true\n"
                       "systemctl stop " + STEM_UNIT + ".service 2>/dev/null || true\n"
                       "systemctl reset-failed " + STEM_UNIT + ".service 2>/dev/null || true\n"
                       "rm -f " + STEM_RING + "\n"
                       "if test -x " + TRIAL + "/probe-select && test -e /dev/shm/" +
                       PROBE_SHM[1:] + "; then " + TRIAL + "/probe-select /dev/shm/" +
                       PROBE_SHM[1:] + " 0 || true; fi\n"
                       "rm -f " + DROPIN + "\n"
                       "systemctl daemon-reload\n"
                       "systemctl restart engine.service\n"
                       "rm -f /dev/shm/" + SHM[1:] + "\n"
                       "rm -f /dev/shm/" + PROBE_SHM[1:] + "\n"
                       "rm -f /dev/shm/" + OUTPUT_SHM[1:] + "\n"
                       "rm -rf " + TRIAL + "\n").encode()
            staged = timer_armed = dropin_written = False
            try:
                ssh("umask 077; mkdir -m 700 " + TRIAL)
                staged = True
                for name, data in (("original", original), ("modified", modified),
                                   ("runengine", redirected_wrapper),
                                   ("runengine.real", redirected_real),
                                   ("restore.sh", restore)) + tuple(
                                       (name, (output / name).read_bytes()) for name, _, _ in recipes):
                    ssh("cat > " + TRIAL + "/" + name + "; chmod 700 " + TRIAL + "/" + name, data)
                if args.pcm_capture:
                    recorder = ("#!/bin/sh\nset -eu\numask 077\n: > " + METER_LOG + "\n"
                                "i=0\nwhile test \"$i\" -lt 90; do\n"
                                "  printf '%s ' \"$(date +%s)\" >> " + METER_LOG + "\n"
                                "  if ! " + TRIAL + "/local-stem-ring-meter " + STEM_RING +
                                " >> " + METER_LOG + "; then\n"
                                "    echo meter-failed >> " + METER_LOG + "\n"
                                "    exit 1\n  fi\n  i=$((i + 1))\ndone\n").encode()
                    ssh("sh -n", recorder)
                    ssh("cat > " + TRIAL + "/record.sh; chmod 700 " + TRIAL +
                        "/record.sh", recorder)
                if args.line_in_probe:
                    ssh("cat > " + TRIAL + "/tonemeter; chmod 700 " + TRIAL + "/tonemeter",
                        (output / "tonemeter").read_bytes())
                hashes = ssh("sha256sum " + TRIAL + "/original " + TRIAL + "/modified").decode()
                if baseline_sha not in hashes or sha(modified) not in hashes:
                    raise RuntimeError("staged launcher hash mismatch")
                dropin = ("[Service]\nExecStart=\nExecStart=" + TRIAL + "/runengine\n").encode()
                ssh("systemd-run --quiet --on-active=180s --unit=" + TIMER +
                    " /bin/sh " + TRIAL + "/restore.sh")
                timer_armed = True
                dropin_written = True
                ssh("cat > " + DROPIN + " && systemctl daemon-reload && " +
                    "systemctl restart engine.service", dropin, timeout=45)
                for _ in range(30):
                    ready = ssh("test -e /dev/shm/" + SHM[1:] +
                                " && echo ready || true").strip() == b"ready"
                    probe_ready = not args.line_in_probe or ssh(
                        "test -e /dev/shm/" + PROBE_SHM[1:] +
                        " && echo ready || true").strip() == b"ready"
                    output_ready = not args.line_in_probe or ssh(
                        "test -e /dev/shm/" + OUTPUT_SHM[1:] +
                        " && echo ready || true").strip() == b"ready"
                    if ready and probe_ready and output_ready:
                        print("observer active; line-in probe off; automatic restore in 180 seconds")
                        return
                    time.sleep(.5)
                raise RuntimeError("observer record did not appear")
            except Exception:
                if staged:
                    try:
                        if dropin_written:
                            ssh("/bin/sh " + TRIAL + "/restore.sh", timeout=45)
                        else:
                            if timer_armed:
                                ssh("systemctl stop " + TIMER + ".timer 2>/dev/null || true")
                            ssh("rm -rf " + TRIAL)
                    except Exception:
                        print("automatic restore timer remains armed; inspect JP24")
                raise
    elif args.action == "status":
        print(ssh(TRIAL + "/deck-render-observer-meter /dev/shm/" + SHM[1:]).decode().strip())
        if args.pcm_capture:
            print(ssh(TRIAL + "/deck-render-pcm-meter /dev/shm/" + SHM[1:]).decode().strip())
    elif args.action == "select":
        if args.pair is None:
            raise RuntimeError("--pair 0..3 required")
        print(ssh(TRIAL + "/probe-select /dev/shm/" + PROBE_SHM[1:] +
                  " " + str(args.pair)).decode().strip())
    elif args.action in ("calibrate", "stem"):
        if not args.line_in_probe or not args.pcm_capture or args.observer_target != "mixer-channel":
            raise RuntimeError("calibrate requires --line-in-probe --pcm-capture --observer-target mixer-channel")
        if ssh("test -x " + TRIAL + "/probe-select && test -x " + TRIAL +
               "/deck-render-pcm-meter && test -x " + TRIAL +
               "/observer-stem-meter && echo ready").strip() != b"ready":
            raise RuntimeError("combined trial is not active")
        pcm_status = ""
        for _ in range(30):
            pcm_status = ssh(TRIAL + "/deck-render-pcm-meter /dev/shm/" + SHM[1:]).decode()
            if pcm_status.count("pcm=ready") == 4:
                break
            time.sleep(1)
        else:
            observer_status = ssh(TRIAL + "/deck-render-observer-meter /dev/shm/" + SHM[1:]).decode()
            raise RuntimeError("four live PCM channels required after 30 seconds:\n" +
                               observer_status + pcm_status)
        meter = TRIAL + "/deck-render-observer-meter /dev/shm/" + SHM[1:]

        def window(require_quiet=False):
            measurements = [parse_channel_meter(ssh(meter)) for _ in range(4)]
            generation = measurements[0][0]
            identities = tuple(row[0] for row in measurements[0][1])
            if generation == 0 or any(item[0] != generation or
                                      tuple(row[0] for row in item[1]) != identities
                                      for item in measurements):
                raise RuntimeError("Engine generation or channel identities changed")
            for slot in range(4):
                calls = [item[1][slot][1] for item in measurements]
                if any(after <= before for before, after in zip(calls, calls[1:])):
                    raise RuntimeError("channel calls did not advance")
                if require_quiet and any(item[1][slot][2] > 2000
                                         for item in measurements):
                    raise RuntimeError("local deck became active during quiet pilot baseline")
            peaks = tuple(int(statistics.median(item[1][slot][2]
                                                for item in measurements))
                          for slot in range(4))
            return generation, identities, peaks

        ssh(TRIAL + "/probe-select /dev/shm/" + PROBE_SHM[1:] + " 0")
        off = window(require_quiet=True)
        try:
            ssh(TRIAL + "/probe-select /dev/shm/" + PROBE_SHM[1:] + " 3")
            time.sleep(.25)
            on = window()
            if off[:2] != on[:2]:
                raise RuntimeError("Engine generation or channel identities changed")
            try:
                selected = pilot_candidate(off[2], on[2])
            except RuntimeError as error:
                raise RuntimeError(f"{error}: off_ppm={off[2]} on_ppm={on[2]}") from error
            stem = ssh(TRIAL + "/observer-stem-meter /dev/shm/" + SHM[1:] +
                       " " + str(on[0]) + " " + str(on[1][selected])).decode().strip()
            peak_match = re.fullmatch(r"local_stem_blocks=(\d+) last_sequence=(\d+) peak_ppm=(\d+)", stem)
            if peak_match is None or int(peak_match[1]) < 6 or int(peak_match[3]) > 1000:
                raise RuntimeError("remote pilot leaked into local stem or meter failed")
            if args.action == "stem":
                if ssh("test -e " + STEM_RING + " && echo exists || true").strip():
                    raise RuntimeError("local stem ring already exists")
                if ssh("systemctl is-active --quiet " + STEM_UNIT + ".service && echo active || true").strip():
                    raise RuntimeError("local stem producer already active")
                ssh("systemctl reset-failed " + STEM_UNIT + ".service 2>/dev/null || true")
                command = ("systemd-run --quiet --collect --unit=" + STEM_UNIT +
                           " --property=Type=exec --property=RuntimeMaxSec=120 " +
                           TRIAL + "/local-stem-producer /dev/shm/" + SHM[1:] +
                           " " + STEM_RING + " " +
                           " ".join(str(value) for value in off[2] + on[2]))
                try:
                    ssh(command)
                    time.sleep(.25)
                    ring_meter = ssh(TRIAL + "/local-stem-ring-meter " + STEM_RING,
                                     timeout=15).decode().strip()
                    match = re.fullmatch(r"local_stem_reads=(\d+) last_frames=(\d+) peak_ppm=(\d+) rms_ppm=(\d+)", ring_meter)
                    if match is None or int(match[1]) < 10 or int(match[3]) > 1000:
                        raise RuntimeError("published local stem failed quiet-pilot check: " + ring_meter)
                except Exception:
                    ssh("systemctl stop " + STEM_UNIT + ".service 2>/dev/null || true; " +
                        "systemctl reset-failed " + STEM_UNIT + ".service 2>/dev/null || true; " +
                        "rm -f " + STEM_RING)
                    raise
        finally:
            ssh(TRIAL + "/probe-select /dev/shm/" + PROBE_SHM[1:] + " 0")
        print("pilot channel slot=", selected + 1, "identity=", hex(on[1][selected]),
              "generation=", on[0], "off_ppm=", off[2], "on_ppm=", on[2], stem)
        if args.action == "stem":
            print("published ring:", ring_meter)
    elif args.action == "stem-measure":
        print(ssh(TRIAL + "/local-stem-ring-meter " + STEM_RING,
                  timeout=15).decode().strip())
    elif args.action == "stem-record":
        if ssh("test -x " + TRIAL + "/record.sh && test -e " + STEM_RING +
               " && echo ready || true").strip() != b"ready":
            raise RuntimeError("calibrated local stem ring required")
        if ssh("test -e " + METER_LOG + " && echo exists || true").strip():
            raise RuntimeError("previous stem measurement log must be reviewed before recording")
        if ssh("systemctl is-active --quiet " + METER_UNIT +
               ".service && echo active || true").strip():
            raise RuntimeError("stem recorder already active")
        ssh("systemctl reset-failed " + METER_UNIT + ".service 2>/dev/null || true")
        ssh("systemd-run --quiet --collect --unit=" + METER_UNIT +
            " --property=Type=exec --property=RuntimeMaxSec=100 " +
            TRIAL + "/record.sh")
        print("recording up to 90 one-second stem windows at", METER_LOG)
    elif args.action == "stem-log":
        print(ssh("cat " + METER_LOG).decode().strip())
    elif args.action == "measure":
        print(ssh(TRIAL + "/tonemeter -path /dev/shm/" + OUTPUT_SHM[1:] +
                  " -duration 2s", timeout=15).decode().strip())
    else:
        ssh("/bin/sh " + TRIAL + "/restore.sh", timeout=45)
        ssh("systemctl stop " + TIMER + ".timer 2>/dev/null || true")
        print("temporary Engine start override removed; Engine restarted; trial files removed")


if __name__ == "__main__":
    main()
