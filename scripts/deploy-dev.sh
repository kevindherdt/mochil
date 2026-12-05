#!/usr/bin/env bash
# Deploy the development box and then prove what it is serving.
#
# Exists because the APK mount drifted ten versions behind the version the box advertised, and the
# script that detects it (check-android-apk.sh) had no caller: not CI, not a make target, not any
# deploy path. A check that is not in a path people walk is not a check.
#
#   ./scripts/deploy-dev.sh          # rebuild, restart, verify, check the APK
#   ./scripts/deploy-dev.sh --no-build   # restart only (image already built)
#
# Two properties this script is responsible for, both of which have silently broken before:
#
#   1. The version is stamped into the binary at build time. `up -d` without `--build` starts the
#      old binary and the box advertises a version it does not run.
#   2. The APK is not compiled with the server. It arrives through a gitignored mount, so nothing in
#      a diff or a code review ever shows it going stale.
set -euo pipefail

cd "$(dirname "$0")/.."

build=--build
for arg in "$@"; do
    case "$arg" in
        --no-build) build= ;;
        -h|--help) sed -n '2,18p' "$0"; exit 0 ;;
        *) echo "unknown argument: $arg" >&2; exit 2 ;;
    esac
done

COMPOSE=(docker compose -f compose.yaml -f compose.override.yaml -f compose.narration.yaml)
VERSION="$(cat VERSION)"
COMMIT="$(git rev-parse --short HEAD)"

if [ -n "$(git status --porcelain)" ]; then
    echo "warning: working tree is dirty; the build includes changes that are not committed:" >&2
    git status --short >&2
fi

echo "deploying $VERSION ($COMMIT)"
MOCHIL_VERSION="$VERSION" MOCHIL_COMMIT="$COMMIT" "${COMPOSE[@]}" up -d $build

container="$("${COMPOSE[@]}" ps -q mochil 2>/dev/null | head -1 || true)"
container="${container:-$(docker ps --format '{{.Names}}' | grep -m1 'mochil-1$' || true)}"
if [ -z "$container" ]; then
    echo "FAIL: no mochil container is running" >&2
    exit 1
fi

echo "waiting for health"
for _ in $(seq 1 30); do
    status="$(docker inspect --format '{{.State.Health.Status}}' "$container" 2>/dev/null || echo unknown)"
    [ "$status" = healthy ] && break
    sleep 1
done
echo "health: $status"

code="$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 http://127.0.0.1:8099/healthz || true)"
echo "/healthz: $code"
[ "$code" = 200 ] || { echo "FAIL: /healthz answered $code" >&2; exit 1; }

# The binary, not the mount: a restart without --build keeps the old stamp.
served="$(curl -s --max-time 10 http://127.0.0.1:8099/api/version | sed -n 's/.*"version"[ :]*"\([^"]*\)".*/\1/p')"
echo "serving: $served (expected $VERSION)"
if [ "$served" != "$VERSION" ]; then
    echo "FAIL: the box advertises $served but VERSION is $VERSION — rebuild (drop --no-build)" >&2
    exit 1
fi

echo
echo "APK the box would hand to a phone:"
./scripts/check-android-apk.sh
