package real

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// hyprlandFocusedApp reads the focused window's class with hyprctl.
var hyprlandFocusedApp = focusedAppQuery{
	present: func() bool { return os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") != "" && programInstalled("hyprctl") },
	ask:     hyprlandActiveClass,
}

func hyprlandActiveClass(ctx context.Context, helper platform.Helper) (string, error) {
	result, err := helper.Run(ctx, "hyprctl", []string{"activewindow", "-j"}, nil)
	if err != nil {
		return "", err
	}
	if result.ExitCode != 0 {
		return "", fmt.Errorf("hyprctl activewindow exited with %d", result.ExitCode)
	}
	var window struct {
		Class string `json:"class"`
	}
	if err := json.Unmarshal(result.Stdout, &window); err != nil || strings.TrimSpace(window.Class) == "" {
		return "", platform.ErrNotFound
	}
	return window.Class, nil
}
