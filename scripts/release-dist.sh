#!/usr/bin/env bash
# release-dist.sh — the release assets of one version, as install.sh and install.ps1 expect them
# (ADR 0050, ADR 0058): static `umbra` and `umbra-tui` archives per platform, `umbra-ai.tar.gz`
# (the tracked files of ai/: the AI-Standard and the Orchestrator, platform independent) and
# checksums.txt. The private repo's and the public mirror's release workflows both run it.
#
# Usage: scripts/release-dist.sh <version> <out dir>
#   RELEASE_PLATFORMS="linux/amd64 ..."   the platforms to build (default: all six)
set -euo pipefail

version=${1:?usage: release-dist.sh <version> <out dir>}
out=${2:?usage: release-dist.sh <version> <out dir>}
platforms=${RELEASE_PLATFORMS:-linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64}
ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$ROOT"
mkdir -p "$out"
out=$(cd "$out" && pwd)

for pair in $platforms; do
  os=${pair%/*} arch=${pair#*/} ext=
  [ "$os" = windows ] && ext=.exe
  stage=$(mktemp -d)
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.Version=${version}" \
    -o "$stage/umbra$ext" ./cmd/umbra
  (cd tui && CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.version=${version}" \
    -o "$stage/umbra-tui$ext" ./cmd/umbra-tui)
  if [ "$os" = windows ]; then
    (cd "$stage" && zip -q "$out/umbra_${os}_${arch}.zip" umbra.exe && zip -q "$out/umbra-tui_${os}_${arch}.zip" umbra-tui.exe)
  else
    tar -C "$stage" -czf "$out/umbra_${os}_${arch}.tar.gz" umbra
    tar -C "$stage" -czf "$out/umbra-tui_${os}_${arch}.tar.gz" umbra-tui
  fi
  rm -rf "$stage"
done

# The AI directory: tracked files only (no .venv or caches), in a stable order and owner.
mtime=$(git log -1 --format=%ct HEAD)
git ls-files -z ai | tar --null -T - --sort=name --owner=0 --group=0 --numeric-owner \
  --mtime="@$mtime" -czf "$out/umbra-ai.tar.gz"

(cd "$out" && sha256sum umbra_* umbra-tui_* umbra-ai.tar.gz > checksums.txt)
cat "$out/checksums.txt"
