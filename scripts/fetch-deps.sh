#!/usr/bin/env bash
# Fetch the native C dependencies used by the Blood build:
#   vendor/miniaudio.h                      microphone capture (miniaudio 0.11.26)
#   vendor/sherpa-onnx/include/c-api.h      keyword spotter C API
#   vendor/sherpa-onnx/lib/*.so             sherpa-onnx + onnxruntime shared libraries
set -euo pipefail

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
VENDOR="${ROOT}/vendor"
MINIAUDIO_TAG="${MINIAUDIO_TAG:-0.11.26}"
SHERPA_VERSION="${SHERPA_VERSION:-1.12.23}"
SHERPA_DIR="${VENDOR}/sherpa-onnx"

mkdir -p "${VENDOR}" "${SHERPA_DIR}/include" "${SHERPA_DIR}/lib"

if [ ! -s "${VENDOR}/miniaudio.h" ]; then
    printf 'Fetching miniaudio %s...\n' "${MINIAUDIO_TAG}"
    curl -fsSL "https://raw.githubusercontent.com/mackron/miniaudio/${MINIAUDIO_TAG}/miniaudio.h" \
        -o "${VENDOR}/miniaudio.h"
fi

if [ ! -s "${SHERPA_DIR}/include/c-api.h" ] || \
   [ ! -s "${SHERPA_DIR}/lib/libsherpa-onnx-c-api.so" ] || \
   [ ! -s "${SHERPA_DIR}/lib/libonnxruntime.so" ]; then
    printf 'Fetching sherpa-onnx %s...\n' "${SHERPA_VERSION}"
    TMP_DIR="$(mktemp -d)"
    trap 'rm -rf "${TMP_DIR}"' EXIT
    ARCHIVE_NAME="sherpa-onnx-v${SHERPA_VERSION}-linux-x64-shared"
    curl -fsSL "https://github.com/k2-fsa/sherpa-onnx/releases/download/v${SHERPA_VERSION}/${ARCHIVE_NAME}.tar.bz2" \
        -o "${TMP_DIR}/sherpa.tar.bz2"
    tar -xjf "${TMP_DIR}/sherpa.tar.bz2" -C "${TMP_DIR}"
    install -Dm755 "${TMP_DIR}/${ARCHIVE_NAME}/lib/libsherpa-onnx-c-api.so" \
        "${SHERPA_DIR}/lib/libsherpa-onnx-c-api.so"
    install -Dm755 "${TMP_DIR}/${ARCHIVE_NAME}/lib/libonnxruntime.so" \
        "${SHERPA_DIR}/lib/libonnxruntime.so"
    curl -fsSL "https://raw.githubusercontent.com/k2-fsa/sherpa-onnx/v${SHERPA_VERSION}/sherpa-onnx/c-api/c-api.h" \
        -o "${SHERPA_DIR}/include/c-api.h"
fi

printf 'Native dependencies ready under %s\n' "${VENDOR}"
