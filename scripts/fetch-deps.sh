#!/usr/bin/env bash
# Fetch and verify the native C dependencies used by the Blood build:
#   vendor/miniaudio.h                      microphone capture (miniaudio 0.11.26)
#   vendor/sherpa-onnx/include/c-api.h      keyword spotter C API
#   vendor/sherpa-onnx/lib/*.so             sherpa-onnx + onnxruntime shared libraries
#
# Every download and extracted file is checked against a pinned SHA-256.
set -euo pipefail

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
VENDOR="${ROOT}/vendor"
MINIAUDIO_TAG="${MINIAUDIO_TAG:-0.11.26}"
SHERPA_VERSION="${SHERPA_VERSION:-1.12.23}"
SHERPA_DIR="${VENDOR}/sherpa-onnx"

if [ "${MINIAUDIO_TAG}" = "0.11.26" ]; then
    MINIAUDIO_SHA256="${MINIAUDIO_SHA256:-6b376c7fbb1352ba1e0e432ab66069b335ea9405e45cb6c30b97ef0f3c9c3e0e}"
fi
if [ "${SHERPA_VERSION}" = "1.12.23" ]; then
    SHERPA_ARCHIVE_SHA256="${SHERPA_ARCHIVE_SHA256:-db01ace06659c1adb6706c8bf26d2e51d2af20b87a560d1368458bfdbe3989a9}"
    SHERPA_CAPI_SHA256="${SHERPA_CAPI_SHA256:-e89d4b3c3b1c580bccea132654b077aca939d5301f6fefb7c003eaa47dba618e}"
    SHERPA_CAPI_LIB_SHA256="${SHERPA_CAPI_LIB_SHA256:-6dfe3d20091eca47c68d936ba6e251c3d48e30765dfe60dc1d93b76193064cd0}"
    SHERPA_ONNXRUNTIME_SHA256="${SHERPA_ONNXRUNTIME_SHA256:-7a6019216c8b6194101291ab8cd1ad9803f087306b10f6f0ef384c52fe879138}"
fi

need_hash() {
    local name="$1"
    if [ -z "${!name:-}" ]; then
        printf 'error: %s is unknown for the overridden version; set %s explicitly\n' "${name}" "${name}" >&2
        exit 1
    fi
}

verify_sha256() {
    local expected="$1"
    local file="$2"
    if ! printf '%s  %s\n' "${expected}" "${file}" | sha256sum -c - >/dev/null 2>&1; then
        printf 'checksum mismatch for %s (expected %s)\n' "${file}" "${expected}" >&2
        exit 1
    fi
}

need_hash MINIAUDIO_SHA256
need_hash SHERPA_ARCHIVE_SHA256
need_hash SHERPA_CAPI_SHA256
need_hash SHERPA_CAPI_LIB_SHA256
need_hash SHERPA_ONNXRUNTIME_SHA256
command -v sha256sum >/dev/null 2>&1 || {
    printf 'missing dependency: sha256sum (coreutils)\n' >&2
    exit 1
}

mkdir -p "${VENDOR}" "${SHERPA_DIR}/include" "${SHERPA_DIR}/lib"

if [ ! -s "${VENDOR}/miniaudio.h" ]; then
    printf 'Fetching miniaudio %s...\n' "${MINIAUDIO_TAG}"
    curl -fsSL "https://raw.githubusercontent.com/mackron/miniaudio/${MINIAUDIO_TAG}/miniaudio.h" \
        -o "${VENDOR}/miniaudio.h"
fi
verify_sha256 "${MINIAUDIO_SHA256}" "${VENDOR}/miniaudio.h"

SHERPA_CAPI="${SHERPA_DIR}/lib/libsherpa-onnx-c-api.so"
SHERPA_ONNX="${SHERPA_DIR}/lib/libonnxruntime.so"
SHERPA_HEADER="${SHERPA_DIR}/include/c-api.h"
if [ ! -s "${SHERPA_HEADER}" ] || [ ! -s "${SHERPA_CAPI}" ] || [ ! -s "${SHERPA_ONNX}" ]; then
    printf 'Fetching sherpa-onnx %s...\n' "${SHERPA_VERSION}"
    TMP_DIR="$(mktemp -d)"
    trap 'rm -rf "${TMP_DIR}"' EXIT
    ARCHIVE_NAME="sherpa-onnx-v${SHERPA_VERSION}-linux-x64-shared"
    curl -fsSL "https://github.com/k2-fsa/sherpa-onnx/releases/download/v${SHERPA_VERSION}/${ARCHIVE_NAME}.tar.bz2" \
        -o "${TMP_DIR}/sherpa.tar.bz2"
    verify_sha256 "${SHERPA_ARCHIVE_SHA256}" "${TMP_DIR}/sherpa.tar.bz2"
    tar -xjf "${TMP_DIR}/sherpa.tar.bz2" -C "${TMP_DIR}"
    install -Dm755 "${TMP_DIR}/${ARCHIVE_NAME}/lib/libsherpa-onnx-c-api.so" "${SHERPA_CAPI}"
    install -Dm755 "${TMP_DIR}/${ARCHIVE_NAME}/lib/libonnxruntime.so" "${SHERPA_ONNX}"
    curl -fsSL "https://raw.githubusercontent.com/k2-fsa/sherpa-onnx/v${SHERPA_VERSION}/sherpa-onnx/c-api/c-api.h" \
        -o "${SHERPA_HEADER}"
    rm -rf "${TMP_DIR}"
    trap - EXIT
fi
verify_sha256 "${SHERPA_CAPI_SHA256}" "${SHERPA_HEADER}"
verify_sha256 "${SHERPA_CAPI_LIB_SHA256}" "${SHERPA_CAPI}"
verify_sha256 "${SHERPA_ONNXRUNTIME_SHA256}" "${SHERPA_ONNX}"

printf 'Native dependencies ready and verified under %s\n' "${VENDOR}"
