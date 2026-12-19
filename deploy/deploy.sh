#!/usr/bin/env bash
# Deployment entry point. Intentionally inert until deploy/config.toml names a
# real target: it refuses to run with the placeholder values.
set -euo pipefail
cd "$(dirname "$0")/.."

host=$(sed -n 's/^host *= *"\(.*\)"/\1/p' deploy/config.toml)
if [ -z "$host" ] || [ "$host" = "TODO" ]; then
  echo "deploy: no target configured in deploy/config.toml" >&2
  exit 1
fi
echo "deploy target: $host (not implemented yet)" >&2
exit 1
