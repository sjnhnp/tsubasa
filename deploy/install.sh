#!/bin/sh
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
#
# Install or seamlessly upgrade tsubasa from the fork's GitHub Releases
# (default: sjnhnp/tsubasa) with SHA-256 verification and automatic
# systemd reload (zero-downtime for active clients on Linux).
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/sjnhnp/tsubasa/main/deploy/install.sh | sudo sh
#   curl -fsSL https://raw.githubusercontent.com/sjnhnp/tsubasa/main/deploy/install.sh | sudo sh -s -- --all
#   sudo sh deploy/install.sh [--version 313.06] [--all] [--install-service] [--no-reload] [--repo owner/repo]
set -eu

REPO="${TSUBASA_REPO:-sjnhnp/tsubasa}"
VERSION=""
INSTALL_ALL=0
INSTALL_SERVICE=0
DO_RELOAD=1
PREFIX="/usr/local/bin"

while [ $# -gt 0 ]; do
	case "$1" in
		--repo)
			REPO="${2:?missing value for --repo}"
			shift 2
			;;
		--version)
			VERSION="${2:?missing value for --version}"
			shift 2
			;;
		--prefix)
			PREFIX="${2:?missing value for --prefix}"
			shift 2
			;;
		--all)
			INSTALL_ALL=1
			shift
			;;
		--install-service)
			INSTALL_SERVICE=1
			shift
			;;
		--no-reload)
			DO_RELOAD=0
			shift
			;;
		-h|--help)
			sed -n '4,12p' "$0"
			exit 0
			;;
		*)
			echo "install.sh: unknown option: $1" >&2
			exit 1
			;;
	esac
done

OS=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$OS" in
	linux|freebsd) ;;
	*)
		echo "install.sh: unsupported OS: $OS" >&2
		exit 1
		;;
esac

RAW_ARCH=$(uname -m)
case "$RAW_ARCH" in
	x86_64|amd64) ARCH="amd64" ;;
	aarch64|arm64) ARCH="arm64" ;;
	*)
		echo "install.sh: unsupported architecture: $RAW_ARCH" >&2
		exit 1
		;;
esac

if [ -z "$VERSION" ]; then
	LOCATION=$(curl -fsSI -o /dev/null -w '%{redirect_url}' "https://github.com/${REPO}/releases/latest")
	if [ -z "$LOCATION" ]; then
		echo "install.sh: could not resolve latest release for ${REPO}" >&2
		exit 1
	fi
	TAG=${LOCATION##*/}
	VERSION=${TAG#v}
else
	VERSION=${VERSION#v}
	TAG="v${VERSION}"
fi

ARCHIVE="tsubasa-${VERSION}-${OS}-${ARCH}.tar.gz"
SUMFILE="SHA256SUMS-${VERSION}"
BASE_URL="https://github.com/${REPO}/releases/download/${TAG}"

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

echo "Fetching ${REPO} ${TAG} (${OS}/${ARCH})..."
curl -fsSL -o "${TMP}/${ARCHIVE}" "${BASE_URL}/${ARCHIVE}"
curl -fsSL -o "${TMP}/${SUMFILE}" "${BASE_URL}/${SUMFILE}"

echo "Verifying SHA-256..."
if command -v sha256sum >/dev/null 2>&1; then
	WANT=$(awk -v f="${ARCHIVE}" '{n=$2; sub(/^\*/, "", n); if (n == f) {print $1; exit}}' "${TMP}/${SUMFILE}")
	GOT=$(sha256sum "${TMP}/${ARCHIVE}" | awk '{print $1}')
elif command -v sha256 >/dev/null 2>&1; then
	WANT=$(awk -v f="${ARCHIVE}" '{n=$2; sub(/^\*/, "", n); if (n == f) {print $1; exit}}' "${TMP}/${SUMFILE}")
	GOT=$(sha256 -q "${TMP}/${ARCHIVE}")
else
	echo "install.sh: neither sha256sum nor sha256 found" >&2
	exit 1
fi
if [ -z "$WANT" ] || [ "$WANT" != "$GOT" ]; then
	echo "install.sh: checksum mismatch for ${ARCHIVE} (want=${WANT:-missing} got=${GOT})" >&2
	exit 1
fi

tar -xzf "${TMP}/${ARCHIVE}" -C "$TMP"
SRC="${TMP}/tsubasa-${VERSION}-${OS}-${ARCH}"
if [ ! -d "$SRC" ]; then
	echo "install.sh: unexpected archive layout in ${ARCHIVE}" >&2
	exit 1
fi

mkdir -p "$PREFIX"
if [ "$INSTALL_ALL" -eq 1 ]; then
	BINS="tsubasa-tun tsubasa-server tsubasa-client tsubasa-middle"
else
	BINS="tsubasa-tun"
fi

for bin in $BINS; do
	if [ ! -f "${SRC}/${bin}" ]; then
		continue
	fi
	if [ -f "${PREFIX}/${bin}" ]; then
		cp -a "${PREFIX}/${bin}" "${PREFIX}/${bin}.bak"
	fi
	install -m 0755 "${SRC}/${bin}" "${PREFIX}/${bin}.new"
	mv -f "${PREFIX}/${bin}.new" "${PREFIX}/${bin}"
	echo "Installed ${PREFIX}/${bin}: $("${PREFIX}/${bin}" -version)"
done

if [ "$INSTALL_SERVICE" -eq 1 ] && [ "$OS" = "linux" ] && command -v systemctl >/dev/null 2>&1; then
	mkdir -p /etc/tsubasa
	if [ ! -f /etc/systemd/system/tsubasa-tun.service ] && [ -f "${SRC}/deploy/systemd/tsubasa-tun.service" ]; then
		install -m 0644 "${SRC}/deploy/systemd/tsubasa-tun.service" /etc/systemd/system/tsubasa-tun.service
		systemctl daemon-reload
		echo "Installed /etc/systemd/system/tsubasa-tun.service"
	fi
	if [ ! -f /etc/tsubasa/tun.env ] && [ -f "${SRC}/deploy/systemd/tun.env.example" ]; then
		install -m 0600 "${SRC}/deploy/systemd/tun.env.example" /etc/tsubasa/tun.env
		echo "Created /etc/tsubasa/tun.env (edit password & flags before starting)."
	fi
fi

if [ "$DO_RELOAD" -eq 1 ] && [ "$OS" = "linux" ] && command -v systemctl >/dev/null 2>&1; then
	if systemctl is-active --quiet tsubasa-tun; then
		echo "Reloading tsubasa-tun service..."
		systemctl reload tsubasa-tun
		sleep 2
		systemctl is-active tsubasa-tun
		echo "Reload complete."
	fi
fi
