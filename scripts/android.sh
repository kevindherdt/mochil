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
#
# With no arguments it runs the unit tests of BOTH flavours. CI compiles direct and store, so testing
# only the direct flavour locally let a store-only compile error reach main: UpdateRejectionTest used
# direct-only code from the shared test set, the android job failed, and every container job was
# skipped as a result.
set -eu
args="$*"
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root/android"

# Gradle needs the SDK location. Non-interactive shells do not always export ANDROID_HOME or
# ANDROID_SDK_ROOT, and local.properties is gitignored, so fall back to the standard install
# locations instead of failing the gate with "SDK location not found".
if [ -z "${ANDROID_HOME:-}" ] && [ -z "${ANDROID_SDK_ROOT:-}" ]; then
  for sdk_root in /opt/android-sdk /opt/android /usr/local/lib/android/sdk "$HOME/Android/Sdk"; do
    if [ -d "$sdk_root/platforms" ] || [ -d "$sdk_root/build-tools" ]; then
      ANDROID_HOME="$sdk_root"
      ANDROID_SDK_ROOT="$sdk_root"
      export ANDROID_HOME ANDROID_SDK_ROOT
      break
    fi
  done
fi

# A release keystore, when one is present, signs local builds too. Without this the same build made
# here and made in CI would carry different keys, and an APK from either would refuse to install over
# the other. The file is gitignored; CI gets the same key from repository secrets.
if [ -f "$root/android/.signing/release.env" ]; then
  set -a
  . "$root/android/.signing/release.env"
  set +a
fi

# Robolectric unpacks its native runtime (fonts, ICU, ~160 MB) plus a temp dir per test into
# java.io.tmpdir, and Gradle/Kotlin daemons write scratch there too. Where /tmp is a tmpfs that is
# all host RAM: ~250 leftover dirs once sat there and took part in a global OOM. Prefer a scratch
# dir on real disk — `-Djava.io.tmpdir` for the test workers, since the JVM ignores TMPDIR.
# MOCHIL_TEST_TMP overrides the location. The default is under the user's cache directory rather
# than `/tmp`, because the whole point is to land somewhere that is not a tmpfs; it needs no
# knowledge of any particular machine's disk layout.
test_tmp_src="${MOCHIL_TEST_TMP:-${XDG_CACHE_HOME:-$HOME/.cache}/mochil-test-tmp}"
test_tmp=""
mkdir -p "$test_tmp_src" 2>/dev/null || true
if [ -d "$test_tmp_src" ] && [ -w "$test_tmp_src" ]; then
  test_tmp="-PtestTmpDir=$test_tmp_src"
  GRADLE_OPTS="${GRADLE_OPTS:-} -Djava.io.tmpdir=$test_tmp_src"
  export GRADLE_OPTS
  TMPDIR="$test_tmp_src"
  export TMPDIR
  find "$test_tmp_src" -maxdepth 1 -name 'robolectric-*' -mtime +1 -exec rm -rf {} + 2>/dev/null || true
fi

# With no task given, test both flavours: CI compiles direct and store, so running only the direct one
# locally let a store-only compile error reach main.
if [ -z "$args" ]; then
  set -- :app:testDirectDebugUnitTest :app:testStoreDebugUnitTest
fi

# `systemctl is-system-running` exits nonzero on a merely degraded host (any
# unrelated failed unit), which silently skipped every cap below. Test for the
# manager's socket instead: degraded is exactly the state this protection is for.
if command -v systemd-run >/dev/null 2>&1 && [ -S /run/systemd/system ]; then
  exec systemd-run --scope --quiet --collect \
    -p CPUQuota=400% -p IOWeight=10 -p MemoryMax=6G \
    -- nice -n 19 ionice -c 3 flock /tmp/gradle.lock ./gradlew --offline --no-daemon --max-workers=1 $test_tmp "$@"
fi
exec nice -n 19 ionice -c 3 flock /tmp/gradle.lock ./gradlew --offline --no-daemon --max-workers=1 $test_tmp "$@"
