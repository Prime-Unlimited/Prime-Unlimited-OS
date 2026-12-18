# JC11S development test — 0.0.10

Target: JC11S, Engine OS 5.4.0, Developer Mode. JP24 remains on 0.0.9.
This is a demo, not a validated scratch exercise. All selected exercises use the
same synthetic target/input curves; the selection and difficulty are carried
through for UI verification. Tempo and rounds determine the demo duration
(four beats per round). No native transport, audio, jog/fader or best-score writes.

1. Update and enable Scratch Trainer Probe. Choose an active four-row waveform
   layout manually. Open its Control Center tile.
2. Select an exercise, difficulty, tempo and rounds; tap START TRAINING.
   The panel closes itself. Close the native Control Center if still open.
3. Check that the banner shows the selection and the round progression, with
   target and explicitly synthetic input on the middle two visual rows only.
   Native waveforms on rows 1 and 4 must remain usable. Record deck IDs shown in
   the lanes. Ambiguous/missing geometry must not be modified.
4. Tap STOP; both overlays must disappear and the native deck view return.
   Reopen the tile; settings from the previous demo should be retained while
   the overlay lives. Start another demo and allow it to finish automatically.
5. Exercise a layout change during the demo and disable the mod during another
   demo. Confirm complete cleanup and normal physical controls. No score saved.

The control-center panel and enabled overlay share a mod-owned session; the
panel can be unloaded without ending it. Discovery uses exact names from the
older JP24 probe and geometry ordering, not a verified JC11S native interface.
A failed discovery times out without changing the engine. No global modloader
or firmware modifications. Hardware and QML runtime validation remain pending.
Local tests: `node mods/scratch-trainer-probe/tests/training_logic.test.js`,
`python3 -m tools.mod_release validate --root .`, pipeline/QML contract tests.
