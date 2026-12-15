<img src="assets/consola.svg" width="80" alt="">

# Consola Ink

**Your terminal, on E Ink.**

Use a Kindle as a live, read-only terminal display. Type on your Linux machine, then watch the prompt, cursor and command output update on E Ink. Close the desktop window and the shell keeps running.

Consola Ink mirrors one terminal pane. It doesn't extend your desktop or give the Kindle a remote shell.

## Try it without a Kindle

Install Rust with Cargo, Python 3, Make and the [Blood tools](https://blood-lang.org/) `bawk` and `bjq`. Run these commands from the project root:

```sh
make demo
python3 -m http.server 8080 --bind 127.0.0.1 --directory target/preview
```

Open [the terminal preview](http://127.0.0.1:8080/kindle.html?terminal) or [the pane switcher](http://127.0.0.1:8080/kindle.html). Both use sample output. Tap the text to toggle controls.

The [Paperwhite 5 landscape preview](http://127.0.0.1:8080/landscape.html) shows an 88 × 28 prompt, diff, log and alignment grid. It approximates the layout, not physical ink or refresh speed.

## Use it at your desk

Follow [the setup guide](docs/setup.md) for a Linux host and a Paperwhite 5 with kterm and a working script launcher.

- Open **Consola Ink** on the desktop or run `consola` to attach to the work session. Run a shell command, editor or coding agent there.
- Open **Consola Ink** in the Kindle Library on the same Wi-Fi network. The viewer retries automatically after a connection loss.
- Press **Ctrl+B**, then **D**, to detach without ending the session. Run `consola` again to resume.
- Use `consola status` to inspect the services. **`consola stop` ends the session and its running programs.** Rebooting also starts a fresh shell.

## How the connection works

| Component | Role |
| --- | --- |
| `consola-session` | Runs a dedicated tmux server and an 88 × 28 Fish terminal. |
| `consola-work` | Reads the active pane and cursor. Serves the local browser view at `127.0.0.1:8731`. |
| `consola-link` | Relays the screen over TLS 1.3 on port 8732. Both devices verify their paired certificates. |
| Kindle viewer | Polls over Wi-Fi and rewrites changed rows in kterm. An unchanged screen returns no frame body. |

Only the relay should be reachable over the LAN. Keep the browser endpoint on loopback: local processes can read it without a certificate. Treat the paired Kindle like a second monitor when displaying sensitive text.

## Development

`make build` builds the Rust host, Go relay and ARMv7 viewer. `make check` runs the Rust and Go tests, ShellCheck and desktop entry validation. See [setup and testing](docs/setup.md) for dependencies and browser checks.

`make replay` compares stock polling with an experimental burst cadence in a disposable session. See [performance experiments](docs/setup.md#performance-experiments) for isolation requirements, on-device comparison and rollback. Burst mode is off by default.

## License

Consola Ink is licensed under the [MIT License](LICENSE). Third-party programs and fonts are not bundled.
