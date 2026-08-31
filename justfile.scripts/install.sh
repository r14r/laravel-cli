#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -ne 2 ]; then
    echo "Usage: $0 <APP_NAME> <INSTALL_ROOT>" >&2
    exit 1
fi

APP=$1
INSTALL_ROOT=$2
INSTALL_TARGET="${INSTALL_ROOT}/${APP}"

mkdir -p "${INSTALL_ROOT}"
cp -f "${APP}" "${INSTALL_TARGET}"
chmod +x "${INSTALL_TARGET}"
echo "Installed Go version to ${INSTALL_TARGET}"
"${INSTALL_TARGET}" --version
