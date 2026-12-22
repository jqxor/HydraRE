#!/bin/sh
set -eu
HYDRARE_LAUNCH_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
cd "$HYDRARE_LAUNCH_DIR"
if [ ! -x ./hydrare ]; then
  echo '未找到 HydraRe 可执行文件，请完整解压发布包。'
  exit 1
fi
exec ./hydrare -open "$@"
