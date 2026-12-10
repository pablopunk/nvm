package design

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSearchBackHasAnAccessibleNameAndRunsOnBack(t *testing.T) {
	clicks := 0
	tester := ui.NewTester(func() {
		SearchRow(SearchData{OnBack: func() { clicks++ }, HideInput: true, Title: "Child"})
	}, 480, 100)
	tester.Frame()
	if _, ok := tester.Find("Back"); !ok {
		t.Fatal("Back control has no accessible name")
	}
	if err := tester.Click("Back"); err != nil {
		t.Fatal(err)
	}
	if clicks != 1 {
		t.Fatalf("Back events=%d, want one", clicks)
	}
}

func TestRootBrandIconIsNotNamedBack(t *testing.T) {
	tester := ui.NewTester(func() { SearchRow(SearchData{HideInput: true, Title: "Root"}) }, 480, 100)
	tester.Frame()
	if _, ok := tester.Find("Back"); ok {
		t.Fatal("root brand icon advertised a nonexistent Back action")
	}
}
