package dictation

import (
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
)

func TestReadyAfterThreeFramesOfAnUnbrokenStreamWithSound(t *testing.T) {
	var tracker readinessTracker
	sound := []bool{false, true, true, true}
	var ready []bool
	for index, hasSound := range sound {
		ready = append(ready, tracker.consume(float64(index)*FrameMillis, hasSound))
	}
	if want := []bool{false, false, false, true}; !slices.Equal(ready, want) {
		t.Fatalf("ready = %v, want %v", ready, want)
	}
}

func TestSilenceForFiveSecondsIsReadyAnyway(t *testing.T) {
	var tracker readinessTracker
	for ms := 0.0; ms < 5000; ms += FrameMillis {
		if tracker.consume(ms, false) {
			t.Fatalf("silence counted as ready at %v ms", ms)
		}
	}
	if !tracker.consume(5000, false) {
		t.Fatal("five seconds of silence did not count as ready")
	}
}

func TestBluetoothGivesASlowProfileSwitchTimeToDeliverAudio(t *testing.T) {
	var tracker readinessTracker
	for ms := 0.0; ms < 4200; ms += FrameMillis {
		if tracker.consume(ms, false) {
			t.Fatalf("profile switch silence counted as ready at %v ms", ms)
		}
	}
	if tracker.consume(4200, true) || tracker.consume(4220, true) || !tracker.consume(4240, true) {
		t.Fatal("slow Bluetooth capture did not become ready after three usable frames")
	}
}

func TestBluetoothReadinessIgnoresProfileSwitchNoise(t *testing.T) {
	if hasBluetoothSignal(frames(1, 2)) {
		t.Fatal("near-digital silence counted as Bluetooth signal")
	}
	if !hasBluetoothSignal(frames(1, 100)) {
		t.Fatal("ordinary microphone input did not count as Bluetooth signal")
	}
}

func TestAGapInTheStreamStartsTheCountAgain(t *testing.T) {
	var tracker readinessTracker
	tracker.consume(0, true)
	tracker.consume(20, true)
	if tracker.consume(1000, true) {
		t.Fatalf("a frame after a gap counted towards the earlier streak")
	}
}

func TestBluetoothNamesNeedTheWait(t *testing.T) {
	for name, want := range map[string]bool{
		"AirPods Pro":            true,
		"Bose QC35":              true,
		"Jabra Evolve":           true,
		"Bluetooth Headset":      true,
		"MacBook Pro Microphone": false,
		"USB Mic":                false,
	} {
		if got := NeedsBluetoothReadiness(name); got != want {
			t.Errorf("NeedsBluetoothReadiness(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestDeviceTitleFindsTheChosenOrTheDefaultDevice(t *testing.T) {
	devices := []platform.MicrophoneDevice{
		{ID: "usb", Title: "USB Mic"},
		{ID: "airpods", Title: "AirPods Pro", Default: true},
	}
	if got := DeviceTitle(devices, "usb"); got != "USB Mic" {
		t.Fatalf("chosen device title = %q", got)
	}
	if got := DeviceTitle(devices, ""); got != "AirPods Pro" {
		t.Fatalf("default device title = %q", got)
	}
	if got := DeviceTitle(devices, "gone"); got != "" {
		t.Fatalf("missing device title = %q, want empty", got)
	}
}
