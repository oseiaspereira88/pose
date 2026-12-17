#!/usr/bin/env bash
# Run from a trusted bundle or an empty download directory.
# Usage: bash install.sh /absolute/path/to/repository [install options]
set -euo pipefail

REPO="oseiaspereira88/pose"
TARGET_DIR="${1:-.}"
if (( $# )); then shift; fi
if [[ ! -d "$TARGET_DIR/.pose" && ! -e "$TARGET_DIR/.git" ]]; then
  echo "Expected a Git checkout or an existing POSE instance at $TARGET_DIR" >&2
  exit 1
fi

# A release bundle ships this script beside the native binary. Prefer that
# binary: going to the provider first would install the *previous* release into
# the target and then validate it with the *new* engine, which is how every
# release ended up gated on the release before it (spec
# pose-installer-local-binary-precedence). Only an executable file literally
# beside this script qualifies — never a PATH lookup, and never when the script
# arrives on stdin (`curl | bash`), where it has no directory of its own.
SCRIPT_PATH="${BASH_SOURCE[0]:-}"
BUNDLED_BIN=""
if [[ -n "$SCRIPT_PATH" && -f "$SCRIPT_PATH" ]]; then
  candidate="$(cd "$(dirname "$SCRIPT_PATH")" && pwd)/pose"
  [[ -x "$candidate" ]] && BUNDLED_BIN="$candidate"
fi

if [[ -n "$BUNDLED_BIN" ]]; then
  POSE_BIN="$BUNDLED_BIN"
  VERSION="$("$POSE_BIN" version | awk 'NR==1{sub(/-dev$/, "", $2); print $2}')"
  echo "[pose-installer] using the native binary beside this script (v${VERSION})"
else
  echo "[pose-installer] fetching latest release version from GitHub (${REPO})..."
  LATEST_TAG=$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" | grep '"tag_name":' | head -n1 | sed -E 's/.*"([^"]+)".*/\1/' || true)

  if [[ ! "$LATEST_TAG" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "Could not resolve a release tag. Use a verified bundle." >&2
    exit 1
  fi

  VERSION="${LATEST_TAG#v}"
  OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
  ARCH="$(uname -m)"

  case "$ARCH" in
    x86_64) ARCH="amd64" ;;
    aarch64|arm64) ARCH="arm64" ;;
  esac

  ASSET="pose_${VERSION}_${OS}_${ARCH}.tar.gz"
  URL="https://github.com/${REPO}/releases/download/${LATEST_TAG}/${ASSET}"

  echo "[pose-installer] downloading POSE v${VERSION} (${OS}_${ARCH})..."
  TMP_DIR=$(mktemp -d)
  trap 'rm -rf "$TMP_DIR"' EXIT

  curl -fsSL "$URL" -o "$TMP_DIR/$ASSET"
  curl -fsSL "${URL%/*}/checksums.txt" -o "$TMP_DIR/checksums.txt"
  expected="$(awk -v name="$ASSET" '$2 == name { print $1 }' "$TMP_DIR/checksums.txt")"
  if command -v sha256sum >/dev/null 2>&1; then
    actual="$(sha256sum "$TMP_DIR/$ASSET")"
  else
    actual="$(shasum -a 256 "$TMP_DIR/$ASSET")"
  fi
  if [[ ! "$expected" =~ ^[a-fA-F0-9]{64}$ || "${actual%% *}" != "$expected" ]]; then
    echo "Missing, duplicate or mismatched checksum for $ASSET" >&2
    exit 1
  fi
  tar -xzf "$TMP_DIR/$ASSET" -C "$TMP_DIR" pose
  INSTALL_DIR="${HOME}/.local/bin"
  mkdir -p "$INSTALL_DIR"
  install -m 0755 "$TMP_DIR/pose" "$INSTALL_DIR/pose"
  POSE_BIN="$INSTALL_DIR/pose"
fi

# Never follow a refused migration with a forced reinstall. Keep the exact
# binary we chose above for migration, manual merge and the final gate.
if [[ -d "$TARGET_DIR/.pose" ]]; then
  (cd "$TARGET_DIR" && "$POSE_BIN" update --no-self)
fi
"$POSE_BIN" install "$TARGET_DIR" "$@"
(cd "$TARGET_DIR" && "$POSE_BIN" check --strict)
echo "[pose-installer] SUCCESS! POSE v${VERSION} ready."
