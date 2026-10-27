#!/bin/sh
set -eu

# Docker creates a missing bind-mount directory as root. Prepare only the two
# application-owned roots, then permanently drop privileges before BoboBooks
# reads configuration or starts serving requests.
install -d -m 0750 -o 65532 -g 65532 /config /data
chown 65532:65532 /config /data

# Restores and host-side editors can replace this private file with a new
# owner. Repair only the conventional application config, never media trees
# or a symlink target outside the config mount. Preserve its private mode.
if [ -f /config/config.json ] && [ ! -L /config/config.json ]; then
  chown 65532:65532 /config/config.json
fi

if command -v su-exec >/dev/null 2>&1; then
  exec su-exec 65532:65532 /opdshelf "$@"
fi
exec gosu 65532:65532 /opdshelf "$@"
