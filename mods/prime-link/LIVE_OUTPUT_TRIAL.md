# JP24 live output-channel trial

`scripts/live_output_trial.py` prepares a short, supervised Engine playback
measurement. `check` is read-only. On 2026-11-30 it verified the exact launcher
SHA-256, the hard link to the Prime Unlimited launcher, an active Engine unit,
an unused trial path, and syntax of the proposed launcher on the JP24 shell.

`start` is intentionally separate. It cross-compiles the passive output tap
and eight-channel meter, stages them in a root-only trial directory, saves the
exact launcher bytes, and arms a 180-second systemd restore timer. It changes
the launcher in place while preserving its hard link. A one-use `/tmp` marker
loads the tap on the next Engine start; any later Engine restart falls back to
the original UI hook. `start` then restarts Engine once and checks that the
output ring exists. `measure` records per-channel RMS and peak levels for 1–10
seconds. `stop` restores the saved launcher, restarts Engine, removes the
trial files and ring, and cancels the timer. If the controlling connection is
lost, the timer performs the same restoration and restart after 180 seconds.

The live commands have **not** been run. They interrupt the current Engine
session and any active playback. Before using them, the owner must confirm
the device is free, stop USB Copy jobs, and be ready to play a known track
while changing the master level or crossfader. Comparing measurements before
and after that change will identify candidate master channels. A channel pair
must still be checked by listening before it is used for a stream.
