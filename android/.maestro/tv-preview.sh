#!/bin/bash
# Switch the debug build between phone and TV interface on the emulator.  Usage: tv-preview.sh on|off
export PATH=$PATH:/opt/android-sdk/platform-tools
app=net.kdhmedia.bobobooks
adb shell settings put secure immersive_mode_confirmations confirmed
adb shell am force-stop $app
if [ "$1" = on ]; then
  adb shell "run-as $app touch files/force-tv"
  adb shell wm size 1920x1080; adb shell wm density 320
else
  adb shell "run-as $app rm -f files/force-tv"
  adb shell wm size reset; adb shell wm density reset
fi
