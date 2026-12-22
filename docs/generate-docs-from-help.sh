#!/usr/bin/env bash

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

{
  echo "# Java Buildpack Memory Calculator Help"
  echo '```'
  (cd "$ROOT_DIR" && go run . -help 2>&1)
  echo '```'
} > "${SCRIPT_DIR}/help.md"