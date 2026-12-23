#!/usr/bin/env bash
set -euo pipefail

REPO="${OPENCODE_VOICE_REPO:-Peter5235252/opencode-voice}"
MODEL_NAME="sherpa-onnx-kws-zipformer-gigaspeech-3.3M-2024-01-01"
MODEL_URL="https://github.com/k2-fsa/sherpa-onnx/releases/download/kws-models/${MODEL_NAME}.tar.bz2"
MODEL_SHA256="f170013b4716e41b62b9bfd809687c207cef798ef9bc6534d524e17af9b6561a"

BIN_DIR="${HOME}/.local/bin"
LIB_DIR="${HOME}/.local/lib/opencode-voice"
DATA_HOME="${XDG_DATA_HOME:-${HOME}/.local/share}"
MODEL_ROOT="${DATA_HOME}/opencode-voice/models"
MODEL_DIR="${MODEL_ROOT}/${MODEL_NAME}"
MAN_DIR="${DATA_HOME}/man/man1"
UNIT_DIR="${XDG_CONFIG_HOME:-${HOME}/.config}/systemd/user"

need() {
    command -v "$1" >/dev/null 2>&1 || {
        printf 'missing dependency: %s\n' "$1" >&2
        exit 1
    }
}

need curl
need tar
need sha256sum
need systemctl

verify_sha256() {
    local expected="$1"
    local file="$2"
    if ! printf '%s  %s\n' "$expected" "$file" | sha256sum -c - >/dev/null 2>&1; then
        printf 'checksum mismatch for %s (expected %s)\n' "$file" "$expected" >&2
        exit 1
    fi
}

# The binary auto-detects a supported terminal emulator at launch time.
terminal_found=0
for terminal in \
    xdg-terminal-exec kitty ghostty alacritty konsole gnome-terminal wezterm \
    ptyxis foot xfce4-terminal tilix terminator xterm x-terminal-emulator; do
    if command -v "$terminal" >/dev/null 2>&1; then
        terminal_found=1
        break
    fi
done
if [ "$terminal_found" -eq 0 ]; then
    printf 'warning: no supported terminal emulator found in PATH.\n' >&2
    printf 'Install kitty, Ghostty, Alacritty, Konsole, GNOME Terminal, WezTerm, foot, or another supported terminal.\n' >&2
    printf 'You can also set OPENCODE_VOICE_TERMINAL or pass --terminal to the service.\n' >&2
fi
command -v opencode >/dev/null 2>&1 || {
    printf 'opencode is not in PATH.\n' >&2
    exit 1
}

mkdir -p "$BIN_DIR" "$LIB_DIR" "$MODEL_ROOT" "$UNIT_DIR"
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

printf 'Downloading the latest opencode-voice release...\n'
ASSET_URL="$(
    curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" \
        | grep -o 'https://[^"]*x86_64-linux\.tar\.gz' \
        | head -n 1
)"

if [ -z "$ASSET_URL" ]; then
    printf 'No x86_64 release asset found for %s.\n' "$REPO" >&2
    printf 'Run the Build workflow on GitHub first.\n' >&2
    exit 1
fi

ASSET_NAME="${ASSET_URL##*/}"
curl -fsSL "$ASSET_URL" -o "${TMP_DIR}/${ASSET_NAME}"
if curl -fsSL "${ASSET_URL}.sha256" -o "${TMP_DIR}/${ASSET_NAME}.sha256"; then
    (cd "$TMP_DIR" && sha256sum -c "${ASSET_NAME}.sha256")
else
    printf 'Release checksum missing for %s; refusing to install unverified binary.\n' "$ASSET_NAME" >&2
    exit 1
fi
tar -xzf "${TMP_DIR}/${ASSET_NAME}" -C "$TMP_DIR"
install -Dm755 "${TMP_DIR}/opencode-voice" "${BIN_DIR}/opencode-voice"
if [ -f "${TMP_DIR}/opencode-voice-help" ]; then
    install -Dm755 "${TMP_DIR}/opencode-voice-help" "${BIN_DIR}/opencode-voice-help"
fi
if [ -d "${TMP_DIR}/lib" ]; then
    install -Dm755 "${TMP_DIR}"/lib/*.so* "${LIB_DIR}/"
fi
if [ -f "${TMP_DIR}/opencode-voice.1" ]; then
    install -Dm644 "${TMP_DIR}/opencode-voice.1" "${MAN_DIR}/opencode-voice.1"
fi

if [ ! -f "${MODEL_DIR}/tokens.txt" ]; then
    printf 'Downloading the offline wake-word model...\n'
    curl -fsSL "$MODEL_URL" -o "${TMP_DIR}/model.tar.bz2"
    verify_sha256 "$MODEL_SHA256" "${TMP_DIR}/model.tar.bz2"
    tar -xjf "${TMP_DIR}/model.tar.bz2" -C "$MODEL_ROOT"
else
    printf 'Wake-word model already present.\n'
fi

cat > "${UNIT_DIR}/opencode-voice.service" <<EOF
[Unit]
Description=OpenCode voice launcher
Documentation=https://github.com/${REPO}
After=graphical-session.target pipewire.service wireplumber.service
PartOf=graphical-session.target
ConditionPathExists=${BIN_DIR}/opencode-voice

[Service]
Type=simple
WorkingDirectory=%h
ExecStart=${BIN_DIR}/opencode-voice --model-dir ${MODEL_DIR}
Restart=on-failure
RestartSec=3
Nice=10
IOSchedulingClass=idle
NoNewPrivileges=true
RuntimeDirectory=opencode-voice
PrivateTmp=true
ProtectSystem=full
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectControlGroups=true
RestrictSUIDSGID=true
LockPersonality=true

[Install]
WantedBy=graphical-session.target
EOF

systemctl --user daemon-reload
systemctl --user enable opencode-voice.service
systemctl --user restart opencode-voice.service

printf '\nInstalled.\n'
printf '  binary:  %s\n' "${BIN_DIR}/opencode-voice"
printf '  help:    %s\n' "${BIN_DIR}/opencode-voice-help"
printf '  man:     %s\n' "${MAN_DIR}/opencode-voice.1"
printf '  libs:    %s\n' "${LIB_DIR}"
printf '  model:   %s\n' "${MODEL_DIR}"
printf '  service: %s\n' "${UNIT_DIR}/opencode-voice.service"
printf '\nSay "Hey, OpenCode" and then open, open mini, mini, open ChatGPT, open Claude, continue/resume, stop, dictate, open Hex, new session, status, help, or never mind within 5 seconds; no command cancels.\n'
printf 'Logs: journalctl --user -u opencode-voice -f\n'
