#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "$0")/.." && pwd)"

go run ./cmd/regengolden --root "$repo_root" "$@"
