#!/bin/sh
# Dev Container Feature installer for inboost-longrun (POSIX sh; works on Alpine/musl).
set -eu

VERSION="${VERSION:-latest}"
REPO="inboost-dev/inboost-longrun"

for cmd in curl tar; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "Error: required tool '$cmd' is not installed in this devcontainer." >&2
    exit 1
  fi
done
if command -v sha256sum >/dev/null 2>&1; then
  SHA_CHECK="sha256sum -c -"
elif command -v shasum >/dev/null 2>&1; then
  SHA_CHECK="shasum -a 256 -c -"
else
  echo "Error: sha256sum or shasum is required." >&2
  exit 1
fi

case "$VERSION" in
  *..*|*/*|*" "*) echo "Invalid VERSION: $VERSION" >&2; exit 1 ;;
esac
if [ "$VERSION" != "latest" ]; then
  if ! printf '%s\n' "$VERSION" | awk 'NR > 1 { exit 1 } !/^v?[0-9]+\.[0-9]+\.[0-9]+([-.][A-Za-z0-9.-]+)?$/ { exit 1 }'; then
    echo "Invalid VERSION: $VERSION" >&2
    exit 1
  fi
  case "$VERSION" in
    v*) ;;
    *) VERSION="v${VERSION}" ;;
  esac
fi

os="$(uname -s)"
if [ "$os" != "Linux" ]; then
  echo "Devcontainer feature supports Linux containers only (got: $os)." >&2
  exit 1
fi

arch="$(uname -m)"
case "$arch" in
  x86_64|amd64)
    archive="inboost-longrun-community-linux-x86_64.tar.gz"
    bin_in_tar="inboost-longrun"
    ;;
  aarch64|arm64)
    archive="inboost-longrun-community-linux-arm64.tar.gz"
    bin_in_tar="inboost-longrun-linux-arm64"
    ;;
  *)
    echo "Unsupported architecture: $arch" >&2
    exit 1
    ;;
esac

CURL="curl --proto =https --tlsv1.2 --connect-timeout 15 --max-time 120 -fsSL"

if [ "$VERSION" = "latest" ]; then
  latest_url="$(curl --proto =https --tlsv1.2 --connect-timeout 15 --max-time 60 -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/${REPO}/releases/latest")"
  resolved="${latest_url##*/}"
  if printf '%s\n' "$resolved" | awk 'NR > 1 { exit 1 } !/^v[0-9]+\.[0-9]+\.[0-9]+([-.][A-Za-z0-9.-]+)?$/ { exit 1 }'; then
    VERSION="$resolved"
  fi
fi

if [ "$VERSION" = "latest" ]; then
  base_url="https://github.com/${REPO}/releases/latest/download"
else
  base_url="https://github.com/${REPO}/releases/download/${VERSION}"
fi

work_dir="$(mktemp -d)"
trap 'rm -rf "$work_dir"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

$CURL "${base_url}/${archive}" -o "${work_dir}/${archive}"
$CURL "${base_url}/SHA256SUMS" -o "${work_dir}/SHA256SUMS"

(
  cd "$work_dir"
  awk -v f="$archive" '$2 == f { print; found=1 } END { exit !found }' SHA256SUMS | $SHA_CHECK
)

tar -xzf "${work_dir}/${archive}" -C "$work_dir" "$bin_in_tar"
chmod 0755 "${work_dir}/${bin_in_tar}"
"${work_dir}/${bin_in_tar}" version >/dev/null
mkdir -p /usr/local/bin
install -m 0755 "${work_dir}/${bin_in_tar}" /usr/local/bin/inboost-longrun

/usr/local/bin/inboost-longrun version
