package appconfig

import "testing"

func TestAndroidModuleRunsUnlessSwitchedOff(t *testing.T) {
	if !(Config{}).ModuleEnabled("android") {
		t.Fatal("existing installs keep the Android app working")
	}
	if (Config{Modules: map[string]bool{"android": false}}).ModuleEnabled("android") {
		t.Fatal("an explicit off must win")
	}
	if (Config{}).ModuleEnabled("video") {
		t.Fatal("video still follows its libraries")
	}
}
