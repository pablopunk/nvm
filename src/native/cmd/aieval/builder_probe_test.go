package main

import "testing"

func TestZeroBillTotalAllowsCouponDeductions(t *testing.T) {
	for _, tt := range []struct {
		text string
		pass bool
	}{
		{"Total $0.00 · Coupon -$20.00", true},
		{"Total: -$20.00 · Tax $0.00", false},
		{"Total: $0.005 · Coupon -$20.00", false},
	} {
		if got := zeroBillTotal.MatchString(tt.text); got != tt.pass {
			t.Errorf("zero total in %q = %t, want %t", tt.text, got, tt.pass)
		}
	}
}

func TestBuilderSurfaceRejectsAnInstalledExtensionWithNoRequestedResult(t *testing.T) {
	converter, _ := builderCaseByID("unit-converter")
	worldClock, _ := builderCaseByID("world-clock")
	todo, _ := builderCaseByID("todo-list")
	for _, tt := range []struct {
		name string
		eval builderCase
		run  extensionRuntime
		pass bool
	}{
		{"wrong conversion", converter, extensionRuntime{Running: true, Search: &searchProbe{Items: 1, Titles: []string{"10 miles"}}}, false},
		{"answer in subtitle", converter, extensionRuntime{Running: true, Search: &searchProbe{Items: 1, Subtitles: []string{"6.214 mi"}}}, true},
		{"widget missing", worldClock, extensionRuntime{Running: true}, false},
		{"widget returned", worldClock, extensionRuntime{Running: true, Widgets: &widgetRender{Count: 1}}, true},
		{"background command for list request", todo, extensionRuntime{Running: true, Commands: []commandRun{{Mode: "no-view"}}}, false},
		{"form alone for list request", todo, extensionRuntime{Running: true, Commands: []commandRun{{View: "form"}}}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			failures := checkBuilderSurface(tt.eval, &tt.run)
			if (len(failures) == 0) != tt.pass {
				t.Fatalf("surface failures = %v, want pass = %t", failures, tt.pass)
			}
		})
	}
}
