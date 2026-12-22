package hyprconfig

import (
	"fmt"
	"strings"
)

// glassIgnoreAlpha is the alpha at or below which a layer surface's pixels are not blurred: the transparent corners
// outside the pane's rounding and the faint edge of its anti-aliasing stay clear, while the pane itself (well above
// it) gets the blur.
const glassIgnoreAlpha = "0.2"

// renderGlassLayerRule blurs the backdrop of the app's layer surfaces, which Hyprland never blurs on its own. It takes
// effect only for a surface that does not ask for its own blur region (GTK before 4.22): Hyprland follows a surface's
// ext-background-effect-v1 region over its rules.
func renderGlassLayerRule(f Format, support Support, namespaces []string) (string, error) {
	if !support.WindowRules {
		return "", fmt.Errorf("layer rules need Hyprland %s or later in this config format", windowRulesV3)
	}
	pattern, err := classPattern(namespaces)
	if err != nil {
		return "", fmt.Errorf("the layer namespace of Nevermind's panels is unknown")
	}
	if f == FormatLua {
		return fmt.Sprintf("hl.layer_rule({ name = %s, match = { namespace = %s }, blur = true, ignore_alpha = %s })",
			luaQuote("nevermind-glass"), luaQuote(pattern), glassIgnoreAlpha), nil
	}
	if strings.ContainsAny(pattern, "#$,") {
		return "", fmt.Errorf("the layer namespace has characters hyprland.conf cannot carry")
	}
	return fmt.Sprintf("layerrule = match:namespace %s, blur on, ignore_alpha %s", pattern, glassIgnoreAlpha), nil
}
