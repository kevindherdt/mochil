#!/bin/sh
# Proves a fresh install works: build the image, boot it against empty volumes, and check that
# someone who has never seen this project gets a usable web UI with no config file, no accounts,
# no libraries and no environment variables. That is the contract "easy to install" means here.
#
# Usage: scripts/install-smoke.sh [--no-build]
#   IMAGE=...  tag to build/run (default opdshelf:install-smoke)
#   PORT=...   host port to publish (default 18099)
set -eu

cd "$(dirname "$0")/.."

image="${IMAGE:-opdshelf:install-smoke}"
port="${PORT:-18099}"
name="opdshelf-install-smoke-$$"
build=1
[ "${1:-}" = "--no-build" ] && build=0

cleanup() {
	docker rm -f "$name" >/dev/null 2>&1 || true
	docker volume rm -f "$name-config" "$name-data" "$name-books" >/dev/null 2>&1 || true
}
trap cleanup EXIT INT TERM

fail() {
	echo "FAIL: $*" >&2
	echo "--- container logs ---" >&2
	docker logs "$name" >&2 2>&1 || true
	exit 1
}

if [ "$build" = 1 ]; then
	echo "== building $image"
	docker build -q -f Containerfile -t "$image" . >/dev/null || fail "image did not build"
fi

echo "== booting with empty volumes and no configuration"
docker volume create "$name-config" >/dev/null
docker volume create "$name-data" >/dev/null
docker volume create "$name-books" >/dev/null
docker run -d --name "$name" -p "127.0.0.1:$port:8080" \
	-v "$name-config:/config" -v "$name-data:/data" -v "$name-books:/books" \
	"$image" >/dev/null || fail "container did not start"

echo -n "== waiting for /healthz"
ready=0
i=0
while [ "$i" -lt 60 ]; do
	code=$(curl -s -o /dev/null -m 2 -w '%{http_code}' "http://127.0.0.1:$port/healthz" || true)
	if [ "$code" = 200 ]; then ready=1; break; fi
	i=$((i + 1))
	printf .
	sleep 1
done
echo
[ "$ready" = 1 ] || fail "healthz never answered 200 (last: ${code:-none})"

# A fresh install must serve the app itself, not an error page and not a redirect loop.
code=$(curl -s -o /tmp/install-smoke-root.html -m 10 -w '%{http_code}' "http://127.0.0.1:$port/")
[ "$code" = 200 ] || fail "root returned $code, want 200"
grep -qi "<html" /tmp/install-smoke-root.html || fail "root did not return HTML"
rm -f /tmp/install-smoke-root.html

# An empty library is a normal first-run state, not a crash: the container keeps running and the
# catalogue answers with an empty feed instead of an error.
[ "$(docker inspect -f '{{.State.Running}}' "$name")" = true ] || fail "container is not running"
code=$(curl -s -o /tmp/install-smoke-opds.xml -m 10 -w '%{http_code}' "http://127.0.0.1:$port/opds/titles")
[ "$code" = 200 ] || fail "empty catalogue returned $code, want 200"
grep -q "<feed" /tmp/install-smoke-opds.xml || fail "empty catalogue did not return an OPDS feed"
rm -f /tmp/install-smoke-opds.xml
code=$(curl -s -o /dev/null -m 10 -w '%{http_code}' "http://127.0.0.1:$port/api/libraries")
[ "$code" = 200 ] || fail "library list returned $code, want 200"

echo "== restarting on the same volumes"
docker restart "$name" >/dev/null || fail "restart failed"
ready=0
i=0
while [ "$i" -lt 60 ]; do
	code=$(curl -s -o /dev/null -m 2 -w '%{http_code}' "http://127.0.0.1:$port/healthz" || true)
	if [ "$code" = 200 ]; then ready=1; break; fi
	i=$((i + 1))
	sleep 1
done
[ "$ready" = 1 ] || fail "healthz did not come back after a restart"

echo "PASS: fresh install serves a usable app with no configuration"
