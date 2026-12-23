# Packaging templates

`install.sh` is the rootless, per-user installer and writes the appropriate
service definition for the detected manager. These templates are for distro
packagers who install the binary at `/usr/bin/opencode-voice` and want native
system service files.

| Manager | Template | Typical install path |
| --- | --- | --- |
| systemd | `opencode-voice.service` | `/usr/lib/systemd/user/opencode-voice.service` or system unit |
| runit | `runit/opencode-voice/run`, `runit/opencode-voice/log/run` | `/etc/sv/opencode-voice/` |
| OpenRC | `openrc/opencode-voice` | `/etc/init.d/opencode-voice` (or user `~/.config/rc/init.d/`) |
| dinit | `dinit/opencode-voice` | `/etc/dinit.d/opencode-voice` (or user `~/.config/dinit.d/`) |
| s6 | `s6/opencode-voice/run` | `/etc/s6/service/opencode-voice/` |
| SysVinit | `sysvinit/opencode-voice` | `/etc/init.d/opencode-voice` |
| XDG autostart | `autostart/opencode-voice.desktop` | `/etc/xdg/autostart/opencode-voice.desktop` |

Adjust `--model-dir` or put the model in the default XDG data path (or set
`model_dir` in the user's config file). The wake-word model and the
`sherpa-onnx`/`onnxruntime` libraries are not bundled by these templates.
