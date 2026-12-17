#!/bin/sh
set -eu

REPO="tortoise10h/avo"
BINARY="avo"
tmp_dir=""

err() {
  printf 'Error: %s\n' "$*" >&2
  exit 1
}

cleanup() {
  if [ -n "${tmp_dir:-}" ]; then
    rm -rf "$tmp_dir"
    tmp_dir=""
  fi
}

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || err "required command not found: $1"
}

fetch() {
  curl --proto '=https' --tlsv1.2 -fsSL "$@"
}

detect_os() {
  os=$(uname -s)
  case "$os" in
    Darwin|darwin) printf 'darwin' ;;
    Linux|linux) printf 'linux' ;;
    *) err "unsupported operating system: $os (download binaries manually from https://github.com/${REPO}/releases)" ;;
  esac
}

detect_arch() {
  arch=$(uname -m)
  case "$arch" in
    x86_64|amd64) printf 'amd64' ;;
    arm64|aarch64) printf 'arm64' ;;
    *) err "unsupported architecture: $arch" ;;
  esac
}

is_valid_tag() {
  case "$1" in
    ""|*[!0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ.-]*|*..*)
      return 1
      ;;
  esac
  printf '%s\n' "$1" | LC_ALL=C awk '/^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z]+(\.[0-9A-Za-z-]+)*)?$/ { ok=1 } END { exit !ok }'
}

is_valid_sha256() {
  case "$1" in
    ""|*[!0123456789abcdef]*)
      return 1
      ;;
  esac
  [ "${#1}" -eq 64 ]
}

resolve_tag() {
  if [ -n "${AVO_VERSION:-}" ]; then
    case "$AVO_VERSION" in
      v*) tag="$AVO_VERSION" ;;
      *) tag="v$AVO_VERSION" ;;
    esac
  else
    effective=$(fetch -o /dev/null -w '%{url_effective}' "https://github.com/${REPO}/releases/latest") \
      || err "failed to resolve latest release tag"
    case "$effective" in
      "https://github.com/${REPO}/releases/tag/"*)
        tag=${effective#"https://github.com/${REPO}/releases/tag/"}
        ;;
      *)
        err "failed to resolve latest release tag (unexpected URL: ${effective:-<empty>})"
        ;;
    esac
  fi

  is_valid_tag "$tag" || err "invalid release tag resolved: ${tag:-<empty>}"
  printf '%s' "$tag"
}

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    out=$(sha256sum "$1") || err "failed to compute sha256 checksum for $1"
  elif command -v shasum >/dev/null 2>&1; then
    out=$(shasum -a 256 "$1") || err "failed to compute sha256 checksum for $1"
  else
    err "required checksum tool not found: install sha256sum or shasum"
  fi
  printf '%s' "$out" | awk '{print tolower($1)}'
}

resolve_install_dir() {
  if [ -n "${AVO_INSTALL_DIR:-}" ]; then
    dir="$AVO_INSTALL_DIR"
  elif [ -d /usr/local/bin ] && [ -w /usr/local/bin ]; then
    dir="/usr/local/bin"
  else
    [ -n "${HOME:-}" ] || err "HOME is not set; specify AVO_INSTALL_DIR explicitly"
    dir="${HOME}/.local/bin"
  fi

  while [ "$dir" != "/" ] && [ "${dir%/}" != "$dir" ]; do
    dir=${dir%/}
  done
  printf '%s' "$dir"
}

main() {
  need_cmd curl
  need_cmd tar
  need_cmd awk
  need_cmd mktemp
  need_cmd install
  need_cmd uname

  os=$(detect_os)
  arch=$(detect_arch)
  tag=$(resolve_tag)
  ver=${tag#v}
  archive="${BINARY}_${ver}_${os}_${arch}.tar.gz"
  base_url="https://github.com/${REPO}/releases/download/${tag}"

  tmp_dir=$(mktemp -d)
  trap cleanup EXIT
  trap 'cleanup; exit 130' INT
  trap 'cleanup; exit 143' TERM

  printf 'Downloading %s %s (%s/%s)...\n' "$BINARY" "$tag" "$os" "$arch"
  fetch "${base_url}/${archive}" -o "${tmp_dir}/${archive}" \
    || err "failed to download ${base_url}/${archive}"
  fetch "${base_url}/checksums.txt" -o "${tmp_dir}/checksums.txt" \
    || err "failed to download ${base_url}/checksums.txt"

  expected=$(awk -v f="$archive" '
    {
      sub(/\r$/, "", $2)
      sub(/^\*/, "", $2)
      if ($2 == f) { print tolower($1); exit }
    }
  ' "${tmp_dir}/checksums.txt")
  is_valid_sha256 "$expected" || err "valid checksum entry for ${archive} not found in checksums.txt"

  actual=$(sha256_file "${tmp_dir}/${archive}")
  is_valid_sha256 "$actual" || err "failed to compute valid sha256 checksum for ${archive}"
  [ "$actual" = "$expected" ] || err "checksum mismatch for ${archive} (expected ${expected}, got ${actual})"

  tar -xzf "${tmp_dir}/${archive}" -C "$tmp_dir" "$BINARY" \
    || err "failed to extract ${BINARY} from ${archive}"

  if [ ! -f "${tmp_dir}/${BINARY}" ] || [ -L "${tmp_dir}/${BINARY}" ]; then
    err "extracted ${BINARY} is not a regular file"
  fi

  install_dir=$(resolve_install_dir)
  mkdir -p "$install_dir"
  install -m 755 "${tmp_dir}/${BINARY}" "${install_dir}/${BINARY}"

  installed_version=$("${install_dir}/${BINARY}" --version 2>/dev/null || printf '%s %s' "$BINARY" "$tag")
  printf 'Installed %s to %s/%s\n' "$installed_version" "$install_dir" "$BINARY"

  case ":${PATH:-}:" in
    *":${install_dir}:"*) ;;
    *)
      printf 'Note: %s is not in your PATH. Add it to your shell config:\n' "$install_dir"
      printf '  export PATH="%s:$PATH"\n' "$install_dir"
      ;;
  esac
}

main "$@"
