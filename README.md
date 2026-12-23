> **Archived — development has halted.**  
> opencode-voice suffered from scope creep: it grew beyond the small, focused tool it started as and no longer fits the direction I want to take. It is no longer maintained. Development continues in **Kestrel**, a general-purpose Linux-first, local-first voice layer: https://github.com/Peter5235252/kestrel

# opencode-voice

A tiny, fully offline wake-word launcher for Linux — now written in
[Blood](https://blood-lang.org), Anomaly's new memory-safe systems language.
Say **"Hey, OpenCode"** and it shows a five-second listening notification. Say a
command during the countdown; if no command is heard, the countdown cancels
without opening OpenCode.

The launcher also integrates with **Hex**, Anomaly's local voice dictation app:
say **"Hey, OpenCode, dictate"** to toggle Hex dictation, or **"Hey, OpenCode,
open Hex"** to open Hex. When Hex is recording, opencode-voice yields instead of
acting on wake phrases, so the two voice tools share the microphone quietly.

Voice commands:

| Phrase | Action |
| --- | --- |
| “Hey, OpenCode” | Show the listening notification; cancel after 5 seconds if no command is heard |
| “Hey, OpenCode, open” | Open OpenCode, skipping the countdown |
| “Hey, OpenCode, open mini” | Open a terminal and run `opencode mini` |
| “Hey, OpenCode, mini” | Open a terminal and run `opencode mini` |
| “Hey, OpenCode, open ChatGPT” | Open `chatgpt.com` in a new Firefox tab, starting Firefox if needed |
| “Hey, OpenCode, open Claude” | Open `claude.ai` in a new Firefox tab, starting Firefox if needed |
| “Hey, OpenCode, continue” | Open a terminal and resume the last session with `opencode --continue` |
| “Hey, OpenCode, resume” | Alias for continue; resumes the last session |
| “Hey, OpenCode, stop” | Interrupt the active OpenCode response immediately |
| “Hey, OpenCode, dictate” | Toggle Hex voice dictation (starts Hex first if it isn't running) |
| “Hey, OpenCode, open Hex” | Start Hex if needed and show its window |
| “Hey, OpenCode, new session” | Open a new OpenCode session |
| “Hey, OpenCode, status” | Report how many OpenCode sessions are currently active |
| “Hey, OpenCode, help” | Open a new terminal window with the voice command help |
| “Hey, OpenCode, never mind” | Cancel the countdown and do nothing |

Commands can be spoken during the countdown, or immediately after the wake
phrase. The notification updates every second so you can see how much time is
left. Because the wake phrase itself contains “open”, an OPEN detected while the
wake phrase is still being decoded is ignored; an “open” spoken later still
opens, after a brief check for a following “mini”, “ChatGPT”, “Claude”, or “Hex”.

Built for a low-power ThinkPad T480:

- **Offline** — no cloud, no API keys, microphone audio stays on the machine.
- **Lightweight** — 3.3M-parameter sherpa-onnx keyword spotter (~20 MB model).
- **Efficient** — 16 kHz mono where PipeWire/PulseAudio/ALSA can provide it via
  miniaudio. A tiny RMS gate skips wake-word decoding while the room is quiet, so
  idle CPU is near zero. The command and mini keyword streams run only during
  the five-second listening window, and active decoding still uses only a
  fraction of one CPU core.
- **Simple** — one Blood binary plus a user service or XDG autostart entry for
  systemd, runit, OpenRC, dinit, s6, SysVinit or any desktop. No Electron, no
  Python, no background daemon framework, no Go toolchain.
- **Controllable** — pause/resume/query the listener, run setup checks, calibrate
  your room noise, and add custom voice commands from a small config file.

## Blood port

The original Go implementation was replaced by a single pure-Blood package in
this repository. C is used only at the native boundary:

| File | Purpose |
| --- | --- |
| `main.blood`, `config.blood`, `gate.blood`, `detector.blood` | CLI/config, wake gate, keyword classification, listener loop |
| `launcher.blood`, `notify.blood`, `opencode.blood` | terminal/browser launching, countdown notification, OpenCode API |
| `hex.blood`, `help.blood`, `wav.blood` | Hex CLI integration, embedded help, offline WAV test mode |
| `control.blood`, `diagnostics.blood`, `custom.blood` | pause/status control files, doctor/calibrate, custom `[[commands]]` |
| `ffi.blood`, `native/audio.c` | miniaudio capture shim polled non-blockingly by Blood |
| `native/sherpa_shim.c` | minimal C ABI shim over the sherpa-onnx keyword spotter |
| `native/process.c` | opportunistic reaping of detached terminal/browser children |

`scripts/fetch-deps.sh` downloads the pinned C dependencies into the ignored
`vendor/` directory and verifies every file against a pinned SHA-256: miniaudio
0.11.26 and sherpa-onnx 1.12.23 (header + `libsherpa-onnx-c-api.so` +
`libonnxruntime.so`). Overriding a version requires supplying the matching
`*_SHA256` environment variables.

## Requirements

- Linux desktop with PipeWire, PulseAudio, or ALSA
- A supported terminal emulator: kitty, Ghostty, Alacritty, Konsole, GNOME
  Terminal, WezTerm, Ptyxis, foot, XFCE4 Terminal, Tilix, Terminator, xterm,
  or `x-terminal-emulator`. `xdg-terminal-exec` is used automatically when
  available.
- `libnotify` (`notify-send`) for the listening countdown
- OpenCode in `PATH`
- Firefox in `PATH` for the ChatGPT and Claude commands
- Optional: [Hex](https://github.com/anomalyco/hex) in `PATH` for the `dictate`
  and `open Hex` commands
- `sha256sum` for verified releases and native dependencies
- A working microphone

## Install

The release binary is built by GitHub Actions. To install the latest release,
the wake-word model, and a service matched to your init system:

```bash
curl -fsSL https://raw.githubusercontent.com/Peter5235252/opencode-voice/main/install.sh | bash
```

Everything is installed under your home directory; **no sudo is required**.
The script installs:

| Path | Purpose |
| --- | --- |
| `~/.local/bin/opencode-voice` | The binary |
| `~/.local/bin/opencode-voice-help` | Voice command help shown by “help” |
| `~/.local/share/man/man1/opencode-voice.1` | Man page |
| `~/.local/lib/opencode-voice/` | Bundled `sherpa-onnx` and `onnxruntime` libraries |
| `~/.local/share/opencode-voice/models/...` | Offline KWS model |
| `~/.local/share/opencode-voice/service/` | Helper scripts for runit/s6/autostart |
| `~/.local/state/opencode-voice/opencode-voice.log` | Log file for non-systemd services |
| systemd | `~/.config/systemd/user/opencode-voice.service` |
| runit | `~/.config/runit/service/opencode-voice/run` |
| OpenRC | `~/.config/rc/init.d/opencode-voice` |
| dinit | `~/.config/dinit.d/opencode-voice` |
| s6 | `~/.config/s6/service/opencode-voice/run` |
| SysVinit (root) | `/etc/init.d/opencode-voice` |
| fallback | `~/.config/autostart/opencode-voice.desktop` |

The installer verifies the release tarball against its published `.sha256`
checksum and the wake-word model against a pinned SHA-256 before installing.

### Non-systemd init systems

No systemd is required. The installer detects the available user service
interface and configures it automatically:

| Manager | Detection / install behavior | Control |
| --- | --- | --- |
| **systemd** | `systemctl --user` user bus responds; installs a user unit with `NoNewPrivileges`, `PrivateTmp`, `ProtectSystem=full` and `RuntimeDirectory=opencode-voice` | `systemctl --user status / restart opencode-voice`; `journalctl --user -u opencode-voice -f` |
| **runit** | `runsvdir` + `sv`; installs a per-user service tree under `~/.config/runit/service/` and starts a user `runsvdir`; if a writable `$SVDIR` exists, links the service into it instead | `sv status ~/.config/runit/service/opencode-voice`; `sv restart ...` |
| **OpenRC** | OpenRC 0.60+ user services (`rc-update --user show` works); installs `~/.config/rc/init.d/opencode-voice` and adds it to the user `default` runlevel | `rc-service --user opencode-voice status / restart` |
| **dinit** | responsive `dinitctl --user`; installs `~/.config/dinit.d/opencode-voice`, enables it and starts it; falls back to autostart if enabling fails | `dinitctl --user status / restart opencode-voice` |
| **s6** | `s6-svscan` + `s6-svc`; installs a per-user s6 service tree under `~/.config/s6/service/` and starts a user `s6-svscan` | `s6-svstat ~/.config/s6/service/opencode-voice`; `s6-svc -r ...` |
| **SysVinit** | When run as root, installs `/etc/init.d/opencode-voice`; non-root installs use autostart | `/etc/init.d/opencode-voice status / restart` |
| **XDG autostart** | Fallback for any desktop (and older OpenRC); starts the listener at login and restarts it if it exits | `opencode-voice status`; `tail -f ~/.local/state/opencode-voice/opencode-voice.log` |

runit, s6 and the autostart fallback all work rootlessly: they supervise or
respawn a per-user listener without touching system directories. Force a
specific manager when detection is ambiguous:

```bash
curl -fsSL .../install.sh | OPENCODE_VOICE_SERVICE_MANAGER=openrc bash
# values: systemd, runit, openrc, dinit, s6, sysvinit, autostart
```

Non-systemd services write their log to
`~/.local/state/opencode-voice/opencode-voice.log` (or
`$XDG_STATE_HOME/opencode-voice/opencode-voice.log`). `opencode-voice status`,
`pause`, `resume`, `doctor` and `calibrate` work identically under every
manager because they use the listener's own control files and do not call the
init system.

## Usage

```text
opencode-voice [OPTIONS]
opencode-voice doctor [OPTIONS]
opencode-voice calibrate [--seconds N] [OPTIONS]
opencode-voice status | pause | resume

  --config <FILE>     Use this configuration file instead of the default
  --no-config         Ignore configuration files
  --model-dir <DIR>   Directory containing the sherpa-onnx KWS model
  --device <NAME>     Input device name (case-insensitive substring)
  --terminal <NAME>   Terminal emulator to use (default: auto-detect)
  --threshold <0-1>   Keyword confidence threshold (default: 0.15)
  --energy-gate <RMS> Skip wake decoding below this RMS (0 disables, default: 0.003)
  --cooldown <SECS>   Ignore repeated launches for this long (default: 4)
  --wav <FILE>        Test a WAV file instead of listening to the microphone
  --dry-run           Detect and log, but do not launch a terminal/browser or change Hex
  --seconds <N>       Calibration duration in seconds (default: 3)
  --list-devices      List available audio input devices and exit
  --doctor            Check model, microphone, terminal, OpenCode, Hex and notifications
  --calibrate         Measure room noise and suggest an --energy-gate value
  --status            Show whether the listener is running, paused or stopped
  --pause             Pause wake-word detection in the running listener
  --resume            Resume wake-word detection in the running listener
  -h, --help          Print help
  -V, --version       Print version
```

### Configuration

Settings can be stored in `~/.config/opencode-voice/config.toml` (or
`$XDG_CONFIG_HOME/opencode-voice/config.toml`). Command-line flags override file
values; `OPENCODE_VOICE_CONFIG` selects another file and `--no-config` ignores
files entirely.

```toml
model_dir = "/home/me/.local/share/opencode-voice/models/sherpa-onnx-kws-zipformer-gigaspeech-3.3M-2024-01-01"
device = "USB"
terminal = "kitty"
threshold = 0.20
energy_gate = 0.004
cooldown = 4
yield_to_hex = true
```

`yield_to_hex = false` disables the automatic yield while Hex is recording.

### Custom voice commands

Add `[[commands]]` sections to the config file to bind a phrase to a local shell
command. The phrase is tokenized at startup using the keyword model's own
`tokens.txt` vocabulary and added to the command stream:

```toml
[[commands]]
phrase = "my notes"
command = "kitty -e nvim ~/notes.md"

[[commands]]
phrase = "night mode"
command = "swaymsg output '*' color 3000"
```

Custom commands run detached through `/bin/sh -c` only when their phrase is
recognized; speech is never interpolated into the command string. Custom phrases
must not start with a built-in trigger word (such as `open`, `status`, or
`stop`) and must not duplicate another command, because the streaming keyword
spotter would fire the built-in command first. Use `--dry-run` to log what
would run without executing it.

### Listener control

```bash
opencode-voice status   # prints running/paused/stopped, exit 0 only when active
opencode-voice pause    # temporarily disable wake-word detection
opencode-voice resume   # re-enable detection
```

Control uses tiny files in `$XDG_RUNTIME_DIR/opencode-voice` (override with
`OPENCODE_VOICE_RUNTIME_DIR`), so no sockets or D-Bus permissions are needed.

### Diagnostics

```bash
opencode-voice doctor              # check model, mic, terminal, OpenCode, Hex, notifications
opencode-voice calibrate           # 3-second quiet measurement + suggested energy_gate
opencode-voice calibrate --seconds 5
```

`doctor` exits non-zero when a required component is missing. `calibrate` prints
the measured average/peak RMS and a suggested `energy_gate` value to paste into
the config file.

Examples:

```bash
# See what the microphone options are called
opencode-voice --list-devices

# Listen on a specific microphone, without opening a terminal or stopping OpenCode
opencode-voice --device "USB" --dry-run

# Use a specific terminal emulator for this run
opencode-voice --terminal alacritty

# Check detection against a WAV file
opencode-voice --wav sample.wav
```

The WAV test also understands the listening window, so
`opencode-voice --wav hey-opencode-continue.wav` prints the wake detection and
then `CONTINUE (continue)` instead of stopping at the wake phrase.

If the default source is not the microphone you want, set it in PipeWire or
pass `--device` to the service. A substring is enough, for example
`--device "Belső hangforrás"`.

### OpenCode and Hex integration

- **OpenCode** commands use the local `opencode` CLI (`opencode`, `opencode
  mini`, `opencode --continue`). **Stop** calls `opencode api` to interrupt every
  session that is currently generating, even when the terminal is not focused.
- **Hex** commands use only the local `hex` CLI. **“dictate”** runs
  `hex dictation toggle`; if Hex isn't running (exit code 3), it runs
  `hex start` and retries the toggle. **“open Hex”** runs `hex start` then
  `hex window show` (when supported). Nothing is sent over the network.
- **Yielding to Hex:** when a wake phrase is heard, opencode-voice asks
  `hex status --json` whether Hex is recording or transcribing. If it is, the
  wake phrase is ignored and the detector resets, so dictation speech never
  triggers OpenCode commands.
- **Spelling:** Hex's own vocabulary helps it write `OpenCode` correctly. A
  good one-time setup next to Hex is:

  ```bash
  hex vocabulary add OpenCode --sounds-like "open code,opencoat"
  ```

### Terminal support

The launcher auto-detects a terminal emulator. It prefers, in order:

1. `--terminal <NAME>` or `OPENCODE_VOICE_TERMINAL`
2. `$TERMINAL`, current-terminal hints (for example `KITTY_PID` or
   `ALACRITTY_SOCKET`), `$TERM_PROGRAM`, or `$TERM`
3. `xdg-terminal-exec` when it is installed and configured
4. the desktop's default (Konsole on KDE, GNOME Terminal/Ptyxis on GNOME,
   XFCE4 Terminal on XFCE)
5. the first installed from: kitty, Ghostty, Alacritty, Konsole, GNOME
   Terminal, WezTerm, Ptyxis, foot, XFCE4 Terminal, Tilix, Terminator, xterm,
   `x-terminal-emulator`

Use `--terminal auto` to clear the `--terminal` pin and fall back to
environment/desktop detection. The same setting can be pinned in the systemd
unit with:

```ini
Environment=OPENCODE_VOICE_TERMINAL=kitty
```

If your terminal is not in the list, installing `xdg-terminal-exec` lets the
launcher use your desktop's registered default terminal instead.

### Tuning

- **Misses the phrase:** lower `--threshold` (try `0.10`), speak a little
  closer, or set the correct PipeWire source.
- **Quiet speech is missed by the efficiency gate:** run
  `opencode-voice calibrate`, or lower `--energy-gate` (for example `0.001`),
  or set it to `0` to decode continuously.
- **False triggers:** raise `--threshold` (try `0.20`–`0.30`) or increase
  `--cooldown`.
- **"Dictate", "continue", "stop", or "help" not recognized:** say the command
  during the five-second listening window. “Help” uses a slightly lower
  per-keyword threshold because it is a short word.
- **Hex commands say it isn't installed:** install Hex and make sure `hex` is
  in `PATH` (or keep Hex running so `hex status --json` can answer).
- **The wrong terminal opens:** pass `--terminal <NAME>`, set
  `OPENCODE_VOICE_TERMINAL=...`, or install `xdg-terminal-exec` and configure
  your preferred terminal there.
- **No notification appears:** install `libnotify` (`notify-send`). Voice
  commands still work without it; only the visual countdown is missing.
- To add another pronunciation, edit `wake_keywords` or `command_keywords` in
  `detector.blood`. The keywords are sentencepiece/BPE pieces and can be
  generated with the model's `bpe.model`.

## How it works

1. The miniaudio C shim (`native/audio.c`) opens the default input at 16 kHz
   mono and copies samples from the realtime audio callback into a
   mutex-protected ring buffer. Blood polls the ring every 100 ms chunk without
   blocking.
2. A cheap RMS gate drops quiet chunks and keeps a half-second preroll. When
   speech starts it replays the preroll, then feeds the always-on wake stream to
   a sherpa-onnx Zipformer2 keyword spotter (through
   `native/sherpa_shim.c`). After a second of silence the wake stream is reset,
   so idle CPU stays near zero. When “Hey, OpenCode” is recognized, it shows a
   `notify-send` notification and starts a five-second countdown driven by the
   main loop.
3. During the countdown the command and mini keyword streams are fed: `open`,
   `open mini`/`mini`, `open ChatGPT`, `open Claude`, `continue`, `stop`,
   `dictate`, `open Hex`, `new session`, `status`, `help`, `never mind`, and any
   custom `[[commands]]` entries. They use the same loaded model, so there is no
   second model and no extra idle CPU.
4. If a command is recognized, the service runs it immediately. Otherwise, if
   no command is heard, the countdown cancels without opening OpenCode.
5. “Open” starts a normal session after a brief check for a following “mini”,
   “ChatGPT”, “Claude”, or “Hex”. “Open mini” and “Mini” run `opencode mini`.
   “Open ChatGPT” and “Open Claude” run `firefox --new-tab` with
   `https://chatgpt.com` or `https://claude.ai`. “Continue” starts
   `opencode --continue`. “Stop” calls the OpenCode API
   (`/api/session/active` and `/api/session/{id}/interrupt`) to interrupt every
   session that is currently generating, even when the terminal is not focused.
   “Dictate” toggles Hex dictation; “open Hex” opens Hex. “New session” starts
   a fresh OpenCode window; “status” reports active OpenCode sessions via a
   notification. Custom phrases run their configured shell command. “Help”
   starts `opencode-voice-help` in a new terminal window.
6. After an action, the streams are reset, stale audio is drained, detached
   children are reaped opportunistically, and the service enters a cooldown
   (4 seconds for launches, 1 second for stop). The main loop also polls the
   pause/resume control file every 200 ms; while paused, audio is drained and
   no wake-word decoding or action happens.

The sherpa-onnx C API exposes only the detected keyword, not per-token
timestamps. Audio immediately after the wake phrase is therefore not replayed
into the command stream; commands are taken from the live stream during the
countdown.

The model and binary are built for x86_64 Linux. The release binary links
against the system `libstdc++`/glibc and the bundled `sherpa-onnx` /
`onnxruntime` shared libraries, and does not require Go or Blood at runtime.

## Build

Builds happen on GitHub Actions, not on the T480. The workflow installs Blood
0.0.19 and Clang on Ubuntu, fetches and verifies the pinned native dependencies,
then runs `blood check`, `blood test`, `blood build`, and the service-manager
shell tests. Release tarballs are published together with a `.sha256` checksum
file and include `service-managers.sh` for the installer.

For local development:

```sh
export PATH="$HOME/.blood/bin:$PATH"
bash scripts/fetch-deps.sh
export BLOOD_CC="$PWD/tools/clang-wrap"
blood check
blood test
blood build opencode.voice.main -o bin/opencode-voice
```

`tools/clang-wrap` is required so the linker records a RUNPATH for the vendored
`libsherpa-onnx-c-api.so` / `libonnxruntime.so` (for release builds set
`OPENCODE_VOICE_DEV_RPATH=0` to keep only `$ORIGIN`/`lib` paths).

Push a tag to publish a release:

```sh
git tag v0.9.5
git push origin v0.9.5
```

You can also run the **Build** workflow manually from the Actions tab.

## Uninstall

Stop and remove the service for the manager you use, then remove the installed
files:

```bash
# systemd
systemctl --user disable --now opencode-voice
rm -f ~/.config/systemd/user/opencode-voice.service
systemctl --user daemon-reload

# runit / s6 (user-supervised trees)
rm -rf ~/.config/runit/service/opencode-voice
rm -rf ~/.config/s6/service/opencode-voice

# OpenRC user service
rc-service --user opencode-voice stop 2>/dev/null || true
rc-update --user del opencode-voice default 2>/dev/null || true
rm -f ~/.config/rc/init.d/opencode-voice

# dinit user service
dinitctl --user disable opencode-voice 2>/dev/null || true
dinitctl --user stop opencode-voice 2>/dev/null || true
rm -f ~/.config/dinit.d/opencode-voice

# fallback autostart
rm -f ~/.config/autostart/opencode-voice.desktop

# shared files
rm -f ~/.local/bin/opencode-voice
rm -f ~/.local/bin/opencode-voice-help
rm -f ~/.local/share/man/man1/opencode-voice.1
rm -rf ~/.local/lib/opencode-voice
rm -rf ~/.local/share/opencode-voice
rm -rf ~/.local/state/opencode-voice
```

## License

MIT — Copyright (c) 2026 Cseman Péter.

The wake-word model is
[`sherpa-onnx-kws-zipformer-gigaspeech-3.3M-2024-01-01`](https://github.com/k2-fsa/sherpa-onnx/releases/tag/kws-models)
and is licensed separately by its authors. miniaudio is public domain/MIT-0.
