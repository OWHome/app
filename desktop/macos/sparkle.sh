#!/bin/bash
set -euo pipefail
work="$PWD/.local-build"
mkdir -p "$work" "$1"
archive="$work/Sparkle.tar.xz"
if [[ ! -e "$archive" ]]; then
  curl -fsSL --retry 2 https://github.com/sparkle-project/Sparkle/releases/download/2.11.1/Sparkle-2.11.1.tar.xz -o "$archive"
fi
echo "d1ab0b72bb04127d1bc3c530a65521a69399149c772d18937e4b5a18a73ade98  $archive" | shasum -a 256 -c -
tar xf "$archive" -C "$1"
