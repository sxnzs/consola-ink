# Consola Ink — Paperwhite 5 execution plan

**Decision:** Keep the read-only terminal and kterm. First measure what reaches the eye, then test two independent changes: a better-fitting landscape layout and faster updates during bursts. Stop at the smallest change that passes. No new service, input channel or permanent status bar.

**Limitation to test:** We want fast visible updates without waking an idle Kindle more often. The viewer deliberately sleeps after every response; we have not established that the E Ink panel, Wi-Fi or tmux is the dominant delay.

## 0 · Evidence and first spike — complete

Source references are relative to `e3e1f0b`.

| Observation | Consequence |
| --- | --- |
| `link/view.go:104–135` waits 350 ms **after** fetching and drawing. | A change just after capture can wait a full sleep plus processing. A faster burst cadence cannot improve the first change after idle. |
| `src/work.rs:39–78` runs a capture command per request. `link/main.go:76–97` checks the ETag **after** reading the full snapshot. | A 304 saves the Wi-Fi body and redraw, not host capture. A globally shorter timer increases idle work. |
| `link/view.go:38–77` already skips unchanged rows. | Terminal bytes written are not physical refreshes. Do not optimize character spans on that assumption. |
| `link/consola-session.service:11` starts at 88 × 28. `link/launch.sh:11` rotates kterm right at size 6. `preview/kindle.html:17–19` simulates 600 × 800 portrait. | The preview cannot establish native fit. `src/work.html:72` also uses a different timer; browser timing is not Kindle timing. |

**Can tmux wake us instead?** In a disposable tmux 3.8a session with the project config, attach `tmux -N -S "$socket" -C attach-session -r -t '=work'`. Drain notifications. Feed 100 numbered markers 20 ms apart into a pane running `cat` on a private FIFO. On each `%output`, run the same combined `capture-pane` and `display-message` command as the host. Also send a cursor-only move and switch windows. Compare dimensions and `#{session_attached}` before, during and after.

Result: **100/100** markers present on first capture; local write to completed capture p50 **1.48 ms**, p95 **2.17 ms**. Cursor and window changes produced events. Size stayed 88 × 28, but attached count went **0 → 1 → 0**. This proves a wake-up path, not transparent observation or end-to-end latency. No relay, Wi-Fi or panel was timed.

## 1 · Establish the baseline — local replay available

- [x] Add a deterministic replay using a private socket and synthetic output only. Keep it separate from the installed `work` session. Include a corner grid, cursor-only motion, line shortening, wide and combining characters, 10 Hz typing, scrolling logs, and a final unique marker.
- [ ] Run stock and candidate builds on the same PW5, firmware, Wi-Fi, frontlight and orientation. Alternate A/B order across three runs. Per run: 10 minutes idle, 20 first updates after 5 seconds quiet, 100 numbered typing updates, 60 seconds of logs, then disconnect/reconnect and resize.
- [ ] Film the source terminal and Kindle together at 60 fps or faster. Count from a marker appearing on the source to the same marker becoming legible on the Kindle. Report first-after-idle and burst p50/p95 separately. Count skipped markers separately; never silently drop them from the comparison. For scrolling, score time to the correct final frame, not playback of every line.
- [ ] Record requests, 200/304 counts, bytes, capture processes/minute, host CPU and viewer memory. Use counters and monotonic durations, never terminal contents or keys. Save a results table with build IDs and device settings. Idle traffic is a proxy, not a battery measurement.

**Gate:** Reproduce stock behavior twice before tuning. If p95 varies by more than 10%, stabilize the setup or collect more runs. All thresholds below are proposed acceptance criteria, not baseline measurements.

## 2 · Make the screen easier to read — independent visual commit

- [x] Add a 1648 × 1236 landscape approximation with configurable cell counts and the replay grid. Keep the existing browser demo.
- [ ] Measure kterm's real rows/columns with `stty size` and compare the grid against the PW5.
- [ ] Compare stock size 6 against one alternative at a time using kterm's `-s` and `-f` flags. Try a slightly heavier, locally available monospace with distinct `0/O`, `1/l/I`. Keep black on white, a steady cursor where supported, and use only spare cells for margins. Do not bundle fonts or change the shared tmux size.
- [ ] Photograph both at normal desk distance. Compare a dense diff, prompt and long log. Check first/last cells, cursor alignment, glyphs and the two-finger menu. Keep connection notices off the healthy screen.

**Gate:** Prefer the candidate in at least two of three reading comparisons, with all 88 × 28 cells visible and no new clipping, wrapping, ghosting or cursor errors. Otherwise retain size 6. Ship this independently of performance work.

## 3 · Reduce burst latency — one viewer-only experiment

- [x] In `link/view.go`, offer an [opt-in experiment](setup.md#performance-experiments): 125 ms after a changed frame and return to 350 ms after two unchanged replies. Keep one request in flight, the existing 3 s error retry, and full redraw on resize/recovery. Unit-test the timing decision without sleeping.
- [ ] Compare against stock with the same font and replay. Measure sustained log traffic as well as typing: a faster timer can increase capture work and flashing. If logs suffer, test a slower sustained cadence rather than queuing frames.

**Ship if** median run p95 for visible burst updates falls ≥20%, skipped-marker rate does not increase, first-after-idle p95 and idle captures/minute regress ≤5%, and final frames, cursor and reconnect are correct. Reject visibly worse flashing or ghosting. If this is good enough at the desk, stop here.

### Local replay results — not a device release gate

Three `make replay` runs on Linux arm64 with tmux 3.8a, each using the same 19-second workload per mode (stock first). The first run preceded the addition of the wake timer and stricter final cursor assertion. All six runs reached the final marker.

| Metric | Stock | Burst |
| --- | ---: | ---: |
| Typing markers seen / 100 | 29, 29, 29 | 78, 78, 79 |
| Requests per run (200 + 304) | 43 + 11 | 103 + 23 |
| Frame body bytes per run | 11,780 | 19,471–19,707 |
| Observed marker age p95 | 99.7–100.2 ms | 96.5–100.3 ms |
| Final frame after logs | 129–144 ms | 44–89 ms |

**Keep burst opt-in.** It captured more intermediate states at 2.33× the requests. The age statistic excludes skipped markers and therefore cannot establish a latency win. The test skips Wi-Fi, TLS and physical painting. CPU, viewer memory, battery, idle behavior over 10 minutes and the filming gate remain unmeasured. No evidence yet justifies changing the default cadence or replacing kterm.

## 4 · Only if measurements justify more work

Choose **one** branch based on the failed metric. Do not stack experiments before measuring each one.

| Remaining problem | Smallest next experiment | Go/no-go |
| --- | --- | --- |
| Excess idle network traffic or duplicate captures | Share one latest snapshot per active source in `src/work.rs`. Add opt-in conditional waits through `link/main.go` and `link/view.go`; start at 2 s with cancellation and explicit timeout tests. Keep immediate GET for old clients. Stop sampling without demand. | ≥75% fewer idle Kindle requests, no increase in idle captures, no stale success on source failure. A timer-driven cache alone does **not** eliminate idle capture. |
| Slow first update or excessive idle captures with one viewer | For `--session` only, try the control-mode observer from §0. Drain continuously, discard payloads, coalesce dirty signals and capture the latest screen. Resync on attach, pane/window changes, gaps and a periodic safety check. Fall back to snapshots on observer failure. | ≥20% lower first-update p95 and ≥80% fewer idle captures. Test desktop attach/detach, focus, session lifecycle, lost events and slow readers. If the extra attached client changes the workflow, reject it. |
| Panel still dominates after delivery | Compare one static page and one changing row via kterm versus a separate FBInk prototype, at identical cadence. Confirm device compatibility and license implications first. Do not change framebuffer rotation or install a replacement launcher. | Only pursue a native renderer for ≥20% lower draw-to-visible p95 with equal or better readability, ghosting, menu access and clean return to Kindle UI. Otherwise keep kterm. |

## Release and rollback

- [ ] Run `make check`, `make demo build` and the [browser checks](setup.md#browser-and-desktop-tests). Verify the ARMv7 viewer on the PW5. Test old/new host and viewer combinations if the protocol changes.
- [ ] Preserve loopback-only capture, paired TLS, read-only GET, bounded frames and no persistence of screen contents. Verify an unpaired client fails and a disconnected source never appears live.
- [ ] Keep the previous viewer and launcher available outside the source tree. Restore only the changed component on failure. Do not re-pair or run `consola stop` to roll back a viewer experiment; it ends the work session.

**Deferred:** agent summaries, themes, extra display modes and a protocol rewrite. They change the product rather than improve the terminal already working on the Kindle.

### References

- [tmux manual: control mode](https://man.openbsd.org/tmux.1#CONTROL_MODE) and [output queue handling](https://github.com/tmux/tmux/blob/master/control.c) — notifications are hints, not a durable screen history.
- [Mosh, §2: State Synchronization Protocol](https://mosh.org/mosh-paper.pdf) — converge on current screen state rather than replaying obsolete output. No transport replacement required.
- [kterm options](https://github.com/bfabiszewski/kterm#readme) and [FBInk device/rotation notes](https://github.com/NiLuJe/FBInk#readme) — try layout controls before taking ownership of the framebuffer.
