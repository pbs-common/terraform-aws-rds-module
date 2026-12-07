#!/usr/bin/env bash

# Unofficial bash strict mode: http://redsymbol.net/articles/unofficial-bash-strict-mode/
set -euo pipefail
IFS=$'\n\t'

GIT_ROOT=$(git rev-parse --show-toplevel)
SRC="$GIT_ROOT/examples/lambda/src"
OUT="$GIT_ROOT/examples/lambda/artifacts"

mkdir -p "$OUT"

pushd "$SRC" >/dev/null
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 \
	go build -trimpath -buildvcs=false -tags lambda.norpc -ldflags='-s -w -buildid=' -o "$OUT/bootstrap" .
popd >/dev/null

# Pin the mtime so identical binaries produce identical zips (and no needless Lambda redeploys).
touch -t 200001010000 "$OUT/bootstrap"
rm -f "$OUT/handler.zip"
pushd "$OUT" >/dev/null
zip -X -q handler.zip bootstrap
popd >/dev/null
