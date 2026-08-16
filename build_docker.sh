#!/usr/bin/env bash
set -euo pipefail

image_name="${1:-hwj-go-0224:local}"
platform="${2:-linux/amd64}"
BUILDER="${BUILDER:-default}"

docker buildx build \
  --builder "${BUILDER}" \
  --platform "${platform}" \
  --network none \
  --load \
  --tag "${image_name}" \
  .
