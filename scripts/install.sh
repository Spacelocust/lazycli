#!/bin/sh
# install.sh — download and install lazcli from its GitHub releases.
#
# Usage:
#   install.sh [-b <dir>] [-h] [version]
#
# Options:
#   -b <dir>   Install directory (default: $HOME/.local/bin). Never uses sudo.
#   -h, --help Show this help and exit.
#
# Arguments:
#   version    Optional release tag to install, e.g. v0.2.0 (default: latest).
#              Must match vX.Y.Z; a pinned install skips latest-resolution.
#
# Examples:
#   curl -fsSL https://raw.githubusercontent.com/Spacelocust/lazycli/main/scripts/install.sh | sh
#   curl -fsSL https://raw.githubusercontent.com/Spacelocust/lazycli/main/scripts/install.sh | sh -s -- v0.2.0
#   ./scripts/install.sh -b "$HOME/bin" v0.2.0
#
# Supported targets: linux/amd64, linux/arm64, darwin/amd64, darwin/arm64.
# Windows is not supported by this script — see the README's manual steps.
#
# The archive's sha256 is verified against the release's checksums.txt BEFORE
# anything is installed. The script works in a temporary directory (cleaned up
# on exit) and moves the binary into place atomically, so a failed run leaves
# no partial state. A starter config.yml is written to the current directory
# only when none exists; an existing config.yml is never touched.

set -eu

BASE_URL="https://github.com/Spacelocust/lazycli"
BINARY="lazycli"

TMP_DIR="" # work directory, removed on exit
STAGED=""  # staged binary inside the install dir, removed on exit

info() { printf '%s\n' "$*"; }
err()  { printf 'install.sh: error: %s\n' "$*" >&2; }
die()  { err "$*"; exit 1; }

cleanup() {
  if [ -n "$STAGED" ]; then rm -f "$STAGED" || true; fi
  if [ -n "$TMP_DIR" ]; then rm -rf "$TMP_DIR" || true; fi
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

usage() {
  cat <<'EOF'
Usage: install.sh [-b <dir>] [-h] [version]

Install lazcli from its GitHub releases (Linux and macOS, amd64/arm64).

Options:
  -b <dir>   Install directory (default: $HOME/.local/bin). Never uses sudo.
  -h, --help Show this help and exit.

Arguments:
  version    Optional release tag, e.g. v0.2.0 (default: latest release).
             Must match vX.Y.Z; pinned installs skip latest-resolution.

Examples:
  curl -fsSL https://raw.githubusercontent.com/Spacelocust/lazycli/main/scripts/install.sh | sh
  curl -fsSL https://raw.githubusercontent.com/Spacelocust/lazycli/main/scripts/install.sh | sh -s -- v0.2.0
  ./scripts/install.sh -b "$HOME/bin" v0.2.0

Windows: this script is POSIX-only; use the manual steps in the README.
EOF
}

# --- arguments ----------------------------------------------------------------
BINDIR=""
if [ -n "${HOME:-}" ]; then
  BINDIR="$HOME/.local/bin"
fi
VERSION=""
OPTIONS=1
while [ $# -gt 0 ]; do
  if [ "$OPTIONS" -eq 1 ]; then
    case "$1" in
      -b)
        [ $# -ge 2 ] || die "option -b requires a directory argument"
        BINDIR=$2
        shift 2
        continue
        ;;
      -h|--help)
        usage
        exit 0
        ;;
      --)
        OPTIONS=0
        shift
        continue
        ;;
      -*)
        die "unknown option: $1 (see --help)"
        ;;
    esac
  fi
  # Positional argument: the optional version pin.
  [ -z "$VERSION" ] || die "unexpected extra argument: $1 (see --help)"
  VERSION=$1
  shift
done

# Strip one trailing slash so the PATH check below compares cleanly.
case "$BINDIR" in
  "") : ;;
  /)  : ;;
  */) BINDIR=${BINDIR%/} ;;
esac
[ -n "$BINDIR" ] || die "no install directory: HOME is not set — pass -b <dir>"

if [ -n "$VERSION" ]; then
  if ! printf '%s\n' "$VERSION" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$'; then
    die "invalid version: '$VERSION' (expected a release tag like v0.2.0, matching vX.Y.Z)"
  fi
fi

# --- required tools -------------------------------------------------------------
for tool in curl uname mktemp grep tar; do
  command -v "$tool" >/dev/null 2>&1 \
    || die "required tool not found: $tool — install it and re-run"
done

# sha256 verification: sha256sum (Linux) or shasum (macOS).
if command -v sha256sum >/dev/null 2>&1; then
  SHA_TOOL=sha256sum
elif command -v shasum >/dev/null 2>&1; then
  SHA_TOOL=shasum
else
  die "required tool not found: sha256sum or shasum — needed to verify the download's checksum"
fi

# check_sha256 <file>: verify "hash  name" lines against files in the current
# directory, using the detected tool.
check_sha256() {
  if [ "$SHA_TOOL" = sha256sum ]; then
    sha256sum -c "$1"
  else
    shasum -a 256 -c "$1"
  fi
}

# --- platform -------------------------------------------------------------------
UNAME_S=$(uname -s)
UNAME_M=$(uname -m)
case "$UNAME_S" in
  Linux)  OS=linux ;;
  Darwin) OS=darwin ;;
  *)
    die "unsupported operating system: $UNAME_S — supported targets: linux/amd64, linux/arm64, darwin/amd64, darwin/arm64 (on Windows, use the manual steps in the README)"
    ;;
esac
case "$UNAME_M" in
  x86_64)        ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *)
    die "unsupported architecture: $UNAME_M — supported architectures: x86_64 (amd64) and aarch64/arm64 (arm64); supported targets: linux/amd64, linux/arm64, darwin/amd64, darwin/arm64"
    ;;
esac
info "Detected platform: $OS/$ARCH"

# --- release tag ------------------------------------------------------------------
if [ -n "$VERSION" ]; then
  TAG=$VERSION
  info "Installing pinned release $TAG"
else
  info "Resolving the latest release..."
  # GitHub redirects /releases/latest to /releases/tag/<tag>; the tag is the
  # final URL's last path segment. No API calls, no JSON parsing.
  if ! EFFECTIVE_URL=$(curl -fsSL --proto '=https' --tlsv1.2 -o /dev/null -w '%{url_effective}' "$BASE_URL/releases/latest"); then
    die "could not resolve the latest release via $BASE_URL/releases/latest — check your network connection (or pin a version: install.sh vX.Y.Z)"
  fi
  TAG=${EFFECTIVE_URL##*/}
  if ! printf '%s\n' "$TAG" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$'; then
    die "could not parse a release tag from the redirect URL: $EFFECTIVE_URL"
  fi
  info "Latest release: $TAG"
fi
VERSION_NUM=${TAG#v}

# --- download ---------------------------------------------------------------------
TMP_DIR=$(mktemp -d "${TMPDIR:-/tmp}/lazycli-install.XXXXXXXX") \
  || die "could not create a temporary directory"

ASSET="${BINARY}_${VERSION_NUM}_${OS}_${ARCH}.tar.gz"
ARCHIVE_URL="$BASE_URL/releases/download/$TAG/$ASSET"
CHECKSUMS_URL="$BASE_URL/releases/download/$TAG/checksums.txt"

# download <url> <dest>: hardened curl — fail on HTTP errors, follow redirects,
# enforce HTTPS with TLS 1.2 or newer.
download() {
  curl -fsSL --proto '=https' --tlsv1.2 -o "$2" "$1"
}

info "Downloading $ASSET..."
download "$ARCHIVE_URL" "$TMP_DIR/$ASSET" \
  || die "failed to download $ARCHIVE_URL — check your network connection and that release $TAG exists"
download "$CHECKSUMS_URL" "$TMP_DIR/checksums.txt" \
  || die "failed to download $CHECKSUMS_URL — check your network connection"

# --- verify the checksum BEFORE installing anything ----------------------------------
# checksums.txt lists every release asset; select only this archive's line.
if ! grep -F "  $ASSET" "$TMP_DIR/checksums.txt" > "$TMP_DIR/checksums.selected"; then
  die "checksums.txt has no entry for $ASSET — refusing to install without verification"
fi
info "Verifying sha256 checksum..."
if ! (cd "$TMP_DIR" && check_sha256 checksums.selected); then
  die "sha256 checksum verification FAILED for $ASSET — the download may be corrupted or tampered with; nothing was installed"
fi
info "Checksum OK."

# --- extract ---------------------------------------------------------------------------
tar -xzf "$TMP_DIR/$ASSET" -C "$TMP_DIR" \
  || die "failed to extract $ASSET — the archive may be corrupted"
[ -f "$TMP_DIR/$BINARY" ] \
  || die "archive $ASSET does not contain the '$BINARY' binary at its root"
chmod 755 "$TMP_DIR/$BINARY"

# --- install (atomic, never sudo) ---------------------------------------------------------
if ! mkdir -p "$BINDIR"; then
  die "cannot create install directory $BINDIR — check its permissions, or choose another directory with -b <dir> (this script never uses sudo)"
fi
# Stage inside the destination directory, then rename: the final mv is an
# atomic rename within one filesystem, so a failure never leaves a
# half-written binary behind.
STAGED="$BINDIR/.$BINARY.new.$$"
if ! mv "$TMP_DIR/$BINARY" "$STAGED"; then
  die "cannot write to $BINDIR — check its permissions, or choose another directory with -b <dir> (this script never uses sudo)"
fi
if ! mv -f "$STAGED" "$BINDIR/$BINARY"; then
  die "cannot move the binary into $BINDIR — check its permissions (this script never uses sudo)"
fi
STAGED=""
info "Installed $BINARY $TAG to $BINDIR/$BINARY"

# --- PATH warning ----------------------------------------------------------------------------
case ":$PATH:" in
  *":$BINDIR:"*) : ;;
  *)
    info "WARNING: $BINDIR is not in your PATH — add it to your shell profile, e.g.:"
    info "  export PATH=\"$BINDIR:\$PATH\""
    ;;
esac

# --- starter config (written only when none exists) ---------------------------------------------
# write_starter_config <path>: the minimal example — one ls Profile registering
# the ls Registered command, with a single confirmed delete Key binding that
# demonstrates the $0 Placeholder. The quoted heredoc keeps $0 literal.
write_starter_config() {
  cat > "$1" <<'EOF'
profiles:
  - name: ls
    registered_commands: [ls]
    key_bindings:
      - key: d
        command: rm -rf $0
        confirm: true
EOF
}

CONFIG="./config.yml"
if [ -e "$CONFIG" ]; then
  info "config.yml already exists in $(pwd) — leaving it untouched."
else
  if ! write_starter_config "$CONFIG"; then
    die "could not write $CONFIG — check the directory's permissions (the binary is installed; create config.yml manually from the example in the README)"
  fi
  info "Wrote a starter config.yml to $(pwd)/config.yml — edit it, then run: $BINARY ls"
fi
info "Done."
