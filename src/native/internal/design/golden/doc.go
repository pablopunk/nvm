// Package golden is the visual regression harness. It renders a view headlessly with ui.NewTester at a
// given size, scale and appearance, and compares the frame with its SHA-256 hash in
// testdata/golden/<group>/sha256.json.
//
// Views must be deterministic: fixtures only, no randomness, no network, no wall clock. The tester's
// clock is fake: it stands still until Advance, and what depends on time (animations, Context.After,
// Context.Now) follows it, so a golden does not depend on when the test runs.
//
// Updating goldens is one command, run in the package directory: go test -run '^TestName$' -update .
// (or go test . -update for every test of the package). A mismatch saves the actual PNG in testdata/golden/_failures/.
// Use -golden-review to inspect all selected frames in _review/. Only hashes belong in Git.
//
// Layer: design (test tooling). It imports MyGo's ui, which the platform grep test allows here only.
package golden
