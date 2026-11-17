#!/bin/sh
# Android builds on this box have taken the whole server down: an R8 run sat at
# 80 MB/s and load 200 for half an hour while the library container and the
# gateway stopped answering. A build is a background job, not an outage, so
# every Gradle invocation goes through here:
#   - one worker, low scheduling priority (org.gradle.priority=low as well)
#   - idle I/O class, so reads and writes yield to the serving container
#   - a CPU quota of four cores out of twelve, so the majority stay free
#
# Usage: scripts/android.sh :app:testDirectDebugUnitTest
set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root/android"

# `systemctl is-system-running` exits nonzero on a merely degraded host (any
# unrelated failed unit), which silently skipped every cap below. Test for the
# manager's socket instead: degraded is exactly the state this protection is for.
if command -v systemd-run >/dev/null 2>&1 && [ -S /run/systemd/system ]; then
  exec systemd-run --scope --quiet --collect \
    -p CPUQuota=400% -p IOWeight=10 -p MemoryMax=6G \
    -- nice -n 19 ionice -c 3 flock /tmp/gradle.lock ./gradlew --offline --no-daemon --max-workers=1 "$@"
fi
exec nice -n 19 ionice -c 3 flock /tmp/gradle.lock ./gradlew --offline --no-daemon --max-workers=1 "$@"
