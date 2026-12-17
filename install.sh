#!/bin/sh
set -eu

REPO="tortoise10h/avo"
BINARY="avo"

err() {
  printf 'Error: %s\n' "$*" >&2
  exit 1
}

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || err "required command not found: $1"
}

detect_os() {
  os=$(uname -s | tr '[:upper:]' '[:lower:]')
  case "$os" in
    darwin|linux) printf '%s' "$os" ;;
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

resolve_tag() {
  if [ -n "${AVO_VERSION:-}" ]; then
    case "$AVO_VERSION" in
      v*) tag="$AVO_VERSION" ;;
      *) tag="v$AVO_VERSION" ;;
    esac
  else
    effective=$(curl -fsSL -o /dev/null -w '%{url_effective}' "https://github.com/${REPO}/releases/latest") \
      || err "failed to resolve latest release tag"
    tag=$(printf '%s' "$effective" | awk -F/ '{print $NF}')
  fi

  case "$tag" in
    v[0-9]*) ;;
    *) err "invalid release tag resolved: ${tag:-<empty>}" ;;
  esac

  printf '%s' "$tag"
}

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    err "required checksum tool not found: install sha256sum or shasum"
  fi
}

resolve_install_dir() {
  if [ -n "${AVO_INSTALL_DIR:-}" ]; then
    printf '%s' "$AVO_INSTALL_DIR"
    return
  fi

  if [ -d /usr/local/bin ] && [ -w /usr/local/bin ]; then
    printf '/usr/local/bin'
  else
    printf '%s/.local/bin' "$HOME"
  fi
}

main() {
  need_cmd curl
  need_cmd tar

  os=$(detect_os)
  arch=$(detect_arch)
  tag=$(resolve_tag)
  ver=${tag#v}
  archive="${BINARY}_${ver}_${os}_${arch}.tar.gz"
  base_url="https://github.com/${REPO}/releases/download/${tag}"

  tmp_dir=$(mktemp -d)
  trap 'rm -rf "$tmp_dir"' EXIT INT TERM

  printf 'Downloading %s %s (%s/%s)...\n' "$BINARY" "$tag" "$os" "$arch"
  curl -fsSL "${base_url}/${archive}" -o "${tmp_dir}/${archive}" \
    || err "failed to download ${base_url}/${archive}"
  curl -fsSL "${base_url}/checksums.txt" -o "${tmp_dir}/checksums.txt" \
    || err "failed to download ${base_url}/checksums.txt"

  expected=$(awk -v f="$archive" '$2 == f { print $1; exit }' "${tmp_dir}/checksums.txt")
  [ -n "$expected" ] || err "checksum entry for ${archive} not found in checksums.txt"

  actual=$(sha256_file "${tmp_dir}/${archive}")
  [ "$actual" = "$expected" ] || err "checksum mismatch for ${archive} (expected ${expected}, got ${actual})"

  tar -xzf "${tmp_dir}/${archive}" -C "$tmp_dir" "$BINARY" \
    || err "failed to extract ${BINARY} from ${archive}"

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
