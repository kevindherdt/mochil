# Emulator checks (Maestro)

Flows run against a throwaway BoboBooks server on the host, not a real library.

1. Start the emulator: `bash /root/start-android.sh` and wait for `sys.boot_completed`.
2. Serve a test server on `127.0.0.1:18097` and an HTTPS front on `127.0.0.1:18443` whose
   certificate is `android/app/src/debug/res/raw/debug_ca.pem` (the debug build trusts it; release builds do not).
   The emulator reaches the host's loopback at `10.0.2.2`.
3. Install `:app:assembleDirectDebug`, then `maestro test --format NOOP connect.yaml`, `browse.yaml`, `settings.yaml`.
   `settings.yaml` expects the library row already scrolled to its end (`adb shell input swipe 280 52 20 52`, twice).

Screenshots land in `~/.maestro/tests/<run>/<flow>/takeScreenshot/`.
