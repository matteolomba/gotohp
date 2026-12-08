#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
Build gotohp with the GUI.

Usage:
  scripts/build.sh [linux|windows] [amd64|arm64]

Environment:
  SKIP_FRONTEND=1   reuse the existing frontend/dist
  NO_DOCKER=1       fail instead of using Docker for a Linux build
EOF
}

if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
  usage
  exit 0
fi

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

TARGET="${1:-}"
if [[ -z "$TARGET" ]]; then
  case "$(uname -s)" in
    Linux*) TARGET=linux ;;
    MINGW*|MSYS*|CYGWIN*) TARGET=windows ;;
    *) echo "unsupported host: $(uname -s); pass linux or windows" >&2; exit 2 ;;
  esac
fi
ARCH="${2:-amd64}"

case "$TARGET" in
  linux|windows) ;;
  *) echo "unknown target: $TARGET (expected linux or windows)" >&2; usage >&2; exit 2 ;;
esac

for tool in go npm; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    echo "missing required tool: $tool" >&2
    exit 1
  fi
done

if [[ ! -f build/windows/info.json ]]; then
  if git cat-file -e HEAD:build/windows/info.json 2>/dev/null; then
    mkdir -p build/windows
    git show HEAD:build/windows/info.json > build/windows/info.json
    echo "restored build/windows/info.json from HEAD (required by version.go)"
  else
    cat >&2 <<'EOF'
missing build/windows/info.json

version.go embeds that file, so it is required for every GUI build and it is
not present in HEAD either. Restore it from the project's release metadata.
EOF
    exit 1
  fi
fi

if [[ "${SKIP_FRONTEND:-0}" != "1" ]]; then
  pushd frontend >/dev/null
  if [[ ! -d node_modules ]]; then
    npm ci --no-audit --no-fund
  fi
  npm run build
  popd >/dev/null
fi

mkdir -p bin

LINUX_LDFLAGS="-w -s"
WINDOWS_LDFLAGS="-w -s -H windowsgui"

build_native_linux() {
  CGO_ENABLED=1 GOOS=linux GOARCH="$ARCH" \
    go build -tags production -trimpath -buildvcs=false \
    -ldflags="$LINUX_LDFLAGS" -o bin/gotohp .
}

build_docker_linux() {
  local image="gotohp-build-linux-${ARCH}"
  local module_cache
  local build_cache
  module_cache="$(go env GOMODCACHE)"
  build_cache="$(go env GOCACHE)"

  if ! docker image inspect "$image" >/dev/null 2>&1; then
    echo "building Docker image $image (first run only)..."
    docker build -t "$image" -f scripts/docker/linux-build.Dockerfile scripts/docker
  fi

  docker run --rm \
    --user "$(id -u):$(id -g)" \
    -e HOME=/tmp \
    -e GOCACHE=/go-build-cache \
    -e GOMODCACHE=/go-mod-cache \
    -e CGO_ENABLED=1 \
    -e GOOS=linux \
    -e GOARCH="$ARCH" \
    -v "$ROOT:/app" \
    -v "$module_cache:/go-mod-cache" \
    -v "$build_cache:/go-build-cache" \
    -w /app \
    "$image" \
    go build -tags production -trimpath -buildvcs=false \
    -ldflags="$LINUX_LDFLAGS" -o bin/gotohp .
}

build_windows() {
  CGO_ENABLED=0 GOOS=windows GOARCH="$ARCH" \
    go build -tags production -trimpath -buildvcs=false \
    -ldflags="$WINDOWS_LDFLAGS" -o bin/gotohp.exe .
}

case "$TARGET" in
  linux)
    if pkg-config --exists gtk4 webkitgtk-6.0 2>/dev/null; then
      build_native_linux
      echo "built bin/gotohp"
    elif [[ "${NO_DOCKER:-0}" == "1" ]]; then
      cat >&2 <<'EOF'
GTK4/WebKitGTK development packages are missing and NO_DOCKER=1.

Debian/Ubuntu:
  sudo apt install pkg-config gcc libgtk-4-dev libwebkitgtk-6.0-dev
EOF
      exit 1
    elif command -v docker >/dev/null 2>&1; then
      build_docker_linux
      echo "built bin/gotohp (Docker)"
    else
      cat >&2 <<'EOF'
GTK4/WebKitGTK development packages and Docker are both unavailable.

Debian/Ubuntu:
  sudo apt install pkg-config gcc libgtk-4-dev libwebkitgtk-6.0-dev
EOF
      exit 1
    fi
    ;;
  windows)
    build_windows
    echo "built bin/gotohp.exe"
    ;;
esac
