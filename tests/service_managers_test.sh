#!/usr/bin/env bash
# Tests for scripts/service-managers.sh using stub service-manager commands.
set -euo pipefail

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
# shellcheck source=../scripts/service-managers.sh
. "${ROOT}/scripts/service-managers.sh"

TMP_ROOT="$(mktemp -d)"
trap 'rm -rf "${TMP_ROOT}"' EXIT
CASE=0

fail() {
    printf 'service-managers test failed: %s\n' "$*" >&2
    exit 1
}

assert_eq() {
    [ "$1" = "$2" ] || fail "expected '$2', got '$1'"
}

assert_file() {
    [ -f "$1" ] || fail "missing file: $1"
}

assert_contains() {
    grep -q -- "$2" "$1" || fail "expected '$2' in $1"
}

# Creates an isolated HOME/XDG tree and stub command directory for one case.
new_case() {
    CASE=$((CASE + 1))
    CASE_DIR="${TMP_ROOT}/case-${CASE}"
    BIN="${CASE_DIR}/bin"
    HOME_DIR="${CASE_DIR}/home"
    STUB_LOG="${CASE_DIR}/calls.log"
    mkdir -p "${BIN}" "${HOME_DIR}"
    : > "${STUB_LOG}"
    export HOME="${HOME_DIR}"
    export XDG_CONFIG_HOME="${HOME_DIR}/.config"
    export XDG_DATA_HOME="${HOME_DIR}/.local/share"
    export XDG_STATE_HOME="${HOME_DIR}/.local/state"
    export STUB_LOG
}

stub() {
    local name="$1"
    local code="${2:-0}"
    cat > "${BIN}/${name}" <<EOF
#!/bin/sh
printf '%s %s\\n' "${name}" "\$*" >> "\${STUB_LOG}"
exit ${code}
EOF
    chmod +x "${BIN}/${name}"
}

run_detect() {
    PATH="${BIN}:/usr/bin:/bin" "$@" detect_service_manager
}

test_detection() {
    # systemd wins when its user manager answers.
    new_case
    stub systemctl 0
    stub dinitctl 1
    stub rc-update 1
    assert_eq "$(PATH="${BIN}:/usr/bin:/bin" detect_service_manager)" "systemd"

    # dinit user manager.
    new_case
    stub systemctl 1
    stub dinitctl 0
    stub rc-update 1
    assert_eq "$(PATH="${BIN}:/usr/bin:/bin" detect_service_manager)" "dinit"

    # OpenRC user services (rc-update --user show succeeds).
    new_case
    stub systemctl 1
    stub dinitctl 1
    stub rc-update 0
    stub rc-service 0
    assert_eq "$(PATH="${BIN}:/usr/bin:/bin" detect_service_manager)" "openrc"

    # runit (runsvdir + sv present; no earlier manager).
    new_case
    stub systemctl 1
    stub dinitctl 1
    stub rc-update 1
    stub runsvdir 0
    stub sv 0
    assert_eq "$(PATH="${BIN}:/usr/bin:/bin" detect_service_manager)" "runit"

    # s6.
    new_case
    stub systemctl 1
    stub dinitctl 1
    stub rc-update 1
    stub s6-svscan 0
    stub s6-svc 0
    assert_eq "$(PATH="${BIN}:/usr/bin:/bin" detect_service_manager)" "s6"

    # Nothing available -> XDG autostart fallback.
    new_case
    assert_eq "$(PATH="${BIN}" detect_service_manager)" "autostart"

    # Explicit override wins and is validated.
    assert_eq "$(OPENCODE_VOICE_SERVICE_MANAGER=autostart PATH="${BIN}:/usr/bin:/bin" detect_service_manager)" "autostart"
    assert_eq "$(OPENCODE_VOICE_SERVICE_MANAGER=runit PATH="${BIN}:/usr/bin:/bin" detect_service_manager)" "runit"
    if OPENCODE_VOICE_SERVICE_MANAGER=bogus PATH="${BIN}:/usr/bin:/bin" detect_service_manager >/dev/null 2>&1; then
        fail "unknown manager override should fail"
    fi
}

test_systemd_install() {
    new_case
    stub systemctl 0
    PATH="${BIN}:/usr/bin:/bin" install_service_manager systemd "${HOME_DIR}/.local/bin/opencode-voice" "/models/kws" "Peter5235252/opencode-voice"
    assert_eq "${OPENCODE_VOICE_INSTALLED_MANAGER}" "systemd"
    UNIT="${XDG_CONFIG_HOME}/systemd/user/opencode-voice.service"
    assert_file "${UNIT}"
    assert_contains "${UNIT}" "ExecStart=${HOME_DIR}/.local/bin/opencode-voice --model-dir /models/kws"
    assert_contains "${UNIT}" "RuntimeDirectory=opencode-voice"
    assert_contains "${UNIT}" "ProtectSystem=full"
    assert_contains "${STUB_LOG}" "systemctl --user daemon-reload"
    assert_contains "${STUB_LOG}" "systemctl --user enable opencode-voice.service"
    assert_contains "${STUB_LOG}" "systemctl --user restart opencode-voice.service"
}

test_runit_install() {
    new_case
    stub runsvdir 0
    stub sv 0
    OPENCODE_VOICE_SERVICE_NO_START=1 PATH="${BIN}:/usr/bin:/bin" install_service_manager runit "${HOME_DIR}/.local/bin/opencode-voice" "/models/kws" "repo"
    assert_eq "${OPENCODE_VOICE_INSTALLED_MANAGER}" "runit"
    RUN="${XDG_CONFIG_HOME}/runit/service/opencode-voice/run"
    assert_file "${RUN}"
    [ -x "${RUN}" ] || fail "runit run script should be executable"
    assert_contains "${RUN}" "${HOME_DIR}/.local/bin/opencode-voice"
    assert_contains "${RUN}" "--model-dir \"/models/kws\""
    assert_file "${XDG_DATA_HOME}/opencode-voice/service/runit-start"
    assert_file "${XDG_CONFIG_HOME}/autostart/opencode-voice.desktop"
    assert_contains "${XDG_CONFIG_HOME}/autostart/opencode-voice.desktop" "runit-start"
}

test_openrc_install() {
    new_case
    stub rc-update 0
    stub rc-service 0
    PATH="${BIN}:/usr/bin:/bin" install_service_manager openrc "${HOME_DIR}/.local/bin/opencode-voice" "/models/kws" "repo"
    assert_eq "${OPENCODE_VOICE_INSTALLED_MANAGER}" "openrc"
    SCRIPT="${XDG_CONFIG_HOME}/rc/init.d/opencode-voice"
    assert_file "${SCRIPT}"
    [ -x "${SCRIPT}" ] || fail "OpenRC script should be executable"
    assert_contains "${SCRIPT}" "#!/sbin/openrc-run"
    assert_contains "${SCRIPT}" "supervisor=supervise-daemon"
    assert_contains "${STUB_LOG}" "rc-update --user add opencode-voice default"
    assert_contains "${STUB_LOG}" "rc-service --user opencode-voice"
}

test_openrc_fallback() {
    new_case
    stub rc-update 1
    stub rc-service 1
    OPENCODE_VOICE_SERVICE_NO_START=1 PATH="${BIN}:/usr/bin:/bin" install_service_manager openrc "${HOME_DIR}/.local/bin/opencode-voice" "/models/kws" "repo"
    assert_eq "${OPENCODE_VOICE_INSTALLED_MANAGER}" "autostart"
    assert_file "${XDG_CONFIG_HOME}/autostart/opencode-voice.desktop"
    assert_file "${XDG_DATA_HOME}/opencode-voice/service/autostart-run"
}

test_dinit_install() {
    new_case
    stub dinitctl 0
    PATH="${BIN}:/usr/bin:/bin" install_service_manager dinit "${HOME_DIR}/.local/bin/opencode-voice" "/models/kws" "repo"
    assert_eq "${OPENCODE_VOICE_INSTALLED_MANAGER}" "dinit"
    SVC="${XDG_CONFIG_HOME}/dinit.d/opencode-voice"
    assert_file "${SVC}"
    assert_contains "${SVC}" "type = process"
    assert_contains "${SVC}" "restart = true"
    assert_contains "${SVC}" "logfile = ${XDG_STATE_HOME}/opencode-voice/opencode-voice.log"
    assert_contains "${STUB_LOG}" "dinitctl --user enable opencode-voice"
    assert_contains "${STUB_LOG}" "dinitctl --user"

    new_case
    stub dinitctl 1
    OPENCODE_VOICE_SERVICE_NO_START=1 PATH="${BIN}:/usr/bin:/bin" install_service_manager dinit "${HOME_DIR}/.local/bin/opencode-voice" "/models/kws" "repo"
    assert_eq "${OPENCODE_VOICE_INSTALLED_MANAGER}" "autostart"
    assert_contains "${STUB_LOG}" "dinitctl --user stop --ignore-unstarted opencode-voice"
}

test_s6_install() {
    new_case
    stub s6-svscan 0
    stub s6-svc 0
    OPENCODE_VOICE_SERVICE_NO_START=1 PATH="${BIN}:/usr/bin:/bin" install_service_manager s6 "${HOME_DIR}/.local/bin/opencode-voice" "/models/kws" "repo"
    assert_eq "${OPENCODE_VOICE_INSTALLED_MANAGER}" "s6"
    RUN="${XDG_CONFIG_HOME}/s6/service/opencode-voice/run"
    assert_file "${RUN}"
    [ -x "${RUN}" ] || fail "s6 run script should be executable"
    assert_file "${XDG_DATA_HOME}/opencode-voice/service/s6-start"
    assert_file "${XDG_CONFIG_HOME}/autostart/opencode-voice.desktop"
    assert_contains "${XDG_CONFIG_HOME}/autostart/opencode-voice.desktop" "s6-start"
}

test_autostart_install() {
    new_case
    OPENCODE_VOICE_SERVICE_NO_START=1 PATH="${BIN}:/usr/bin:/bin" install_service_manager autostart "${HOME_DIR}/my bin/opencode-voice" "/models/kws" "repo"
    assert_eq "${OPENCODE_VOICE_INSTALLED_MANAGER}" "autostart"
    HELPER="${XDG_DATA_HOME}/opencode-voice/service/autostart-run"
    DESKTOP="${XDG_CONFIG_HOME}/autostart/opencode-voice.desktop"
    assert_file "${HELPER}"
    assert_file "${DESKTOP}"
    assert_contains "${HELPER}" "MODEL_DIR=/models/kws"
    assert_contains "${HELPER}" "sleep 3"
    assert_contains "${DESKTOP}" "[Desktop Entry]"
    assert_contains "${DESKTOP}" "autostart-run"
    local hint
    hint="$(service_control_hint autostart)"
    case "${hint}" in
        *"opencode-voice status"*) ;;
        *) fail "autostart control hint missing status command" ;;
    esac
}

test_labels_and_hints() {
    assert_eq "$(service_manager_label systemd)" "systemd user service"
    assert_eq "$(service_manager_label runit)" "runit user service"
    assert_eq "$(service_manager_label openrc)" "OpenRC user service"
    assert_eq "$(service_manager_label dinit)" "dinit user service"
    assert_eq "$(service_manager_label s6)" "s6 user service"
    assert_eq "$(service_manager_label autostart)" "XDG desktop autostart"
    for manager in systemd runit openrc dinit s6 sysvinit autostart; do
        service_control_hint "${manager}" | grep -q . || fail "empty control hint for ${manager}"
    done
}

test_detection
test_systemd_install
test_runit_install
test_openrc_install
test_openrc_fallback
test_dinit_install
test_s6_install
test_autostart_install
test_labels_and_hints

printf 'service-managers tests passed\n'
