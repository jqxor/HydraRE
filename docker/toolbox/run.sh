#!/usr/bin/env sh
set -eu
ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)"
: "${HYDRARE_WORKSPACE:=$ROOT}"
export HYDRARE_WORKSPACE
if [ "$#" -eq 0 ]; then
  echo "用法: docker/toolbox/run.sh <命令>"
  echo "示例: docker/toolbox/run.sh 'jadx --version'"
  exit 1
fi
exec docker compose -f "$(dirname -- "$0")/compose.yml" run --rm toolbox "$*"
