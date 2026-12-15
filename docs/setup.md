# Setup and testing

These steps describe a **new installation**. Don't overwrite an existing pairing. Keep private keys, device addresses and actual terminal output out of the source tree.

## Requirements

- Linux with systemd user services, a recent tmux that supports `-N`, Fish at `/usr/bin/fish`, and Kitty for the desktop launcher.
- Rust with edition 2024 support, Go 1.24 or later, GNU Make, Bash, and OpenSSL with `req -not_before` support. Install ShellCheck and desktop-file-utils for `make check`.
- A Kindle that can already run Library shell launchers and kterm. The reference device is a Paperwhite 5 with a 1236 × 1648 screen. The scripts expect `/mnt/us/extensions/kterm` and its 300 dpi keyboard layout. Consola Ink doesn't install kterm or change the firmware.
- A trusted home network. Reserve a stable IPv4 address for the Linux host. The examples below use documentation addresses; substitute real values.

## Build and pair

Run from the checkout in Bash. Use an empty, private staging directory outside the checkout. The pairing script creates two identities. Only public certificates cross between the devices.

```bash
make build
host_ip=192.0.2.10
data="$HOME/.local/share/consola"
stage=$(mktemp -d "$XDG_RUNTIME_DIR/consola.XXXXXXXX")
./link/pair "$stage/pair"
```

Install the host side. Keep `~/.local/bin` on the launcher and shell paths.

```bash
mkdir -p "$HOME/.local/bin" "$HOME/.local/share/applications" "$HOME/.local/share/systemd/user"
install -d -m700 "$data" "$data/runtime"
install -m600 "$stage"/pair/{host.key,host.crt,display.crt} "$data/"
printf 'CONSOLA_LISTEN=%s:8732\n' "$host_ip" > "$data/host.conf"
install -m755 target/release/{consola,consola-link} "$data/runtime/"
ln -s "$(command -v tmux)" "$data/runtime/tmux"
install -m644 link/tmux.conf "$data/runtime/"
install -m755 link/start "$HOME/.local/bin/consola"
install -m644 link/consola.desktop "$HOME/.local/share/applications/"
install -Dm644 assets/consola.svg "$HOME/.local/share/icons/hicolor/scalable/apps/consola.svg"
install -m644 link/consola-*.service "$HOME/.local/share/systemd/user/"
systemctl --user daemon-reload
systemctl --user enable --now consola-session.service consola-work.service consola-link.service
consola status
```

User services start with the user manager. Check `loginctl show-user "$USER" -p Linger` if you need the session to start before login or survive logout.

## Install the viewer

Mount the Kindle's USB storage. Replace the example mount point. Confirm the existing kterm installation and create a **new** extension directory before copying.

```bash
mountpoint="/run/media/$USER/Kindle"
dest="$mountpoint/extensions/consola"
test -f "$mountpoint/extensions/kterm/bin/kterm" &&
    test ! -e "$mountpoint/documents/Consola.sh" &&
    mkdir "$dest" || exit 1
cp "$stage"/pair/{display.key,display.crt,host.crt} "$dest/"
cp target/release/display link/{launch.sh,view.sh} "$dest/"
printf '%s:8732\n' "$host_ip" > "$dest/address"
cp link/Consola.sh "$mountpoint/documents/"
sync -f "$mountpoint"
```

Safely eject the device. After verifying both installations, remove the temporary pairing directory. Never put `host.key` on the Kindle. Anyone who copies the viewer's private key and certificate could impersonate that display. Replace the pairing if a device is lost.

## Network and recovery

Allow TCP 8732 from the Kindle to the host only. Never forward this port from the internet. Never expose TCP 8731 on the LAN.

For systems with an existing nftables `inet filter input` chain and an enabled `nftables.service`, review `link/install-firewall` before use. This optional helper adds a live rule and a service drop-in. It takes the Wi-Fi interface, Kindle IPv4 and host IPv4 in that order. Use reserved addresses for both devices. Other firewall managers need their own equivalent rule.

If the Kindle says **Waiting for the NUC**, check `consola status`, Wi-Fi, the firewall and both clocks. The address in the Kindle extension must agree with `host.conf`. An address change requires updating both files and the firewall rule, then restarting `consola-link.service`. Restarting just the relay preserves the shell.

## Browser and desktop tests

Run these on a development host with TCP 8731 free. Do not stop a working session to run them. Install the Playwright Chromium runtime first. The second check opens a disposable Kitty window and uses Fish.

```bash
make demo build
uv run --no-project --with playwright python check.py
uv run --no-project --with playwright python check_work.py
```

The first check covers the browser UI, piped output and a simulated Rex command. The second checks live keyboard input, cursor rendering and disconnect behavior. Neither test requires a Kindle.

## Performance experiments

**Local A/B.** Use a development machine with TCP 8731 free or a sandbox with private loopback. Never stop an existing session for this test. With the build dependencies, Python 3, tmux and Fish installed, run `make replay`. It takes about 38 seconds. The test uses a temporary tmux socket, synthetic output, the release Rust host, a loopback HTTP test relay and the Go fetch, draw and timing code. It does not use your certificates, Kindle or LAN. The normal Go suite tests paired TLS separately.

Each mode gets the same 19-second sequence. Compare the number of 10 Hz typing markers captured out of 100, skipped markers, HTTP 200/304 counts, body and terminal byte counts, and final-frame time. Captures/minute is averaged over the **whole mixed workload**, not idle. Observed age counts only sampled markers, not skipped ones. It ends when the Go renderer builds a string, not when ink changes. Neither a higher marker count nor lower age alone demonstrates better battery life or visible latency.

**Layout.** Run `make demo` and open `target/preview/landscape.html` in a modern browser. The initial 88 × 28 is the source size. To approximate your display, run `stty size` in kterm with the same orientation, keyboard and font settings (not in the mirrored Linux session). For example, if it reports `32 94`, append `?rows=32&cols=94` to the preview URL. Compare the Grid corners and cursor against a photo. For a font trial, change only the size argument in a backup copy of the launcher, keep the same cadence, and restore size 6 if the grid no longer fits.

**Optional Kindle A/B.** Keep a backup of the working `display` and `view.sh`. With the viewer closed, update only those two files from `target/release/display` and `link/view.sh` in the existing Kindle extension. Leave the address, keys, certificates, launcher and services alone. Start without a file named `burst` in the extension directory for stock timing. For the candidate, close the viewer, create an empty file named `burst` next to `display`, eject safely and relaunch. Remove that file and relaunch to revert. Do not use the marker with an older binary.

The candidate waits 125 ms after a changed frame and after the first unchanged reply, then returns to 350 ms on the second unchanged reply. Errors still retry after 3 seconds. Sustained output can cost more CPU, Wi-Fi traffic and panel updates.

In a disposable 88 × 28 work pane, run `python3 replay.py --emit` for a quick visual check or add `--full` for the filming sequence (about 13 minutes, including 10 minutes of intentional idle). It clears the pane and prints only synthetic output. Compare stock and candidate under the [same conditions](execution-plan.md) before adopting either change. Test reconnect and resize manually after playback.
