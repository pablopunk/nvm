package hyprconfig

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

const luaAltSpace = `{"modmask":8,"key":"SPACE","dispatcher":"HL.Dispatcher(exec_cmd)","arg":"210"}`

func bindsPalette(f *fixture, binds string) bool {
	f.fake.binds = "[" + binds + "]"
	return UserBindRunsAction(context.Background(), f.env, Detect(context.Background(), f.env), "palette-toggle")
}

func TestUserLuaBindThatOpensThePaletteIsFound(t *testing.T) {
	for name, source := range map[string]string{
		"helper":              `bind("ALT + SPACE", "Nevermind", "/home/me/.local/bin/nevermind run palette-toggle")`,
		"dispatcher":          `hl.bind('ALT + space', hl.dsp.exec_cmd('nevermind run palette-toggle'))`,
		"launcher":            `bind("ALT + SPACE", "Nevermind", "uwsm-app -- nevermind run palette-toggle") -- opens it`,
		"modifier variable":   `hl.bind(mainMod .. " + SPACE", hl.dsp.exec_cmd("nevermind run palette-toggle"))`,
		"several lines":       "hl.bind(\n  \"ALT + SPACE\",\n  hl.dsp.exec_cmd(\"nevermind run palette-toggle\")\n)",
		"key alone in a call": `bind_alt("SPACE", "Nevermind", "nevermind run palette-toggle")`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, "0.57.2", map[string]string{"hyprland.lua": `require("bindings")`, "bindings.lua": source})
			if !bindsPalette(f, luaAltSpace) {
				t.Fatalf("not found in %s", source)
			}
		})
	}
}

func TestLuaConfigThatDoesNotOpenThePaletteIsNotTakenForIt(t *testing.T) {
	const opens = `bind("ALT + SPACE", "Nevermind", "nevermind run palette-toggle")`
	for name, test := range map[string]struct{ file, source, binds string }{
		"commented out":  {"bindings.lua", "-- " + opens, luaAltSpace},
		"not loaded":     {"bindings.lua", opens, `{"modmask":64,"key":"SPACE","dispatcher":"HL.Dispatcher(global)","arg":"1"}`},
		"another action": {"bindings.lua", `bind("ALT + SPACE", "Dictate", "nevermind run command:dictate")`, luaAltSpace},
		"own module":     {"nevermind.lua", opens, luaAltSpace},
		"not Lua":        {"notes.txt", opens, luaAltSpace},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, "0.57.2", map[string]string{"hyprland.lua": "", test.file: test.source})
			if bindsPalette(f, test.binds) {
				t.Fatal("taken for a palette bind")
			}
		})
	}
}

func TestUserClassicBindIsReadFromTheCompositor(t *testing.T) {
	f := newFixture(t, "0.54.0", map[string]string{"hyprland.conf": ""})
	if !bindsPalette(f, `{"modmask":8,"key":"space","dispatcher":"exec","arg":"uwsm app -- nevermind run palette-toggle"}`) {
		t.Fatal("a classic bind that opens the palette was not found")
	}
	if bindsPalette(f, `{"modmask":8,"key":"space","dispatcher":"exec","arg":"nevermind run palette-toggle-other"}`) {
		t.Fatal("another action was taken for the palette")
	}
}

func TestUserBindIsFoundThroughALinkedConfigFolder(t *testing.T) {
	f := newFixture(t, "0.57.2", map[string]string{"hyprland.lua": `bind("ALT + SPACE", "Nevermind", "nevermind run palette-toggle")`})
	real := filepath.Join(f.home, "dotfiles")
	if err := os.Rename(f.dir, real); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, f.dir); err != nil {
		t.Skip("this system does not let the test make links:", err)
	}
	if !bindsPalette(f, luaAltSpace) {
		t.Fatal("not found through the link")
	}
}
