#!/usr/bin/env bash
set -euo pipefail

clear

cat <<'EOF'
OpenCode Voice - voice commands
===============================

  "Hey, OpenCode"              Start listening for five seconds
  "Hey, OpenCode, open"        Open OpenCode
  "Hey, OpenCode, open mini"   Run opencode mini
  "Hey, OpenCode, mini"        Run opencode mini
  "Hey, OpenCode, open ChatGPT"  Open ChatGPT in Firefox
  "Hey, OpenCode, open Claude"   Open Claude in Firefox
  "Hey, OpenCode, continue"    Resume the last session (opencode --continue)
  "Hey, OpenCode, resume"      Alias for continue
  "Hey, OpenCode, stop"        Interrupt the active OpenCode response
  "Hey, OpenCode, dictate"     Toggle Hex voice dictation
  "Hey, OpenCode, open Hex"    Open Hex (starts it if needed)
  "Hey, OpenCode, new session" Start a new OpenCode session
  "Hey, OpenCode, status"      Report active OpenCode sessions
  "Hey, OpenCode, help"        Show this help window
  "Hey, OpenCode, never mind"  Cancel the countdown and do nothing

After "Hey, OpenCode", say open, open mini, mini, open ChatGPT, open Claude,
continue/resume, stop, dictate, open Hex, new session, status, help, or never
mind within five seconds. If no command is heard, the countdown cancels without
opening OpenCode.

The microphone audio is processed entirely offline by the local wake-word
model. Only "opencode-voice", the local OpenCode API, and the local `hex`
CLI are used; no audio or text is sent to a cloud service. While Hex is
recording a dictation, opencode-voice yields instead of acting on wake words.

Listener control and diagnostics
-------------------------------
  opencode-voice status
  opencode-voice pause
  opencode-voice resume
  opencode-voice doctor
  opencode-voice calibrate

Service and autostart
---------------------
  The installer detects systemd, runit, OpenRC, dinit, s6 or SysVinit, and
  falls back to an XDG desktop autostart entry. Force a choice with
  OPENCODE_VOICE_SERVICE_MANAGER=systemd|runit|openrc|dinit|s6|sysvinit|autostart

  systemd:   systemctl --user status opencode-voice
             systemctl --user restart opencode-voice
             journalctl --user -u opencode-voice -f
  runit:     sv status ~/.config/runit/service/opencode-voice
             sv restart ~/.config/runit/service/opencode-voice
  OpenRC:    rc-service --user opencode-voice status
             rc-service --user opencode-voice restart
  dinit:     dinitctl --user status opencode-voice
             dinitctl --user restart opencode-voice
  s6:        s6-svstat ~/.config/s6/service/opencode-voice
             s6-svc -r ~/.config/s6/service/opencode-voice
  fallback:  opencode-voice status
  logs (non-systemd): tail -f ~/.local/state/opencode-voice/opencode-voice.log

EOF

printf 'Press Enter to close...'
read -r _
