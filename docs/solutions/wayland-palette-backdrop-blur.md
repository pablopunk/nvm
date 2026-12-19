# Wayland Palette Backdrop Blur

**Status: Fixed, awaiting CI and on-device validation** (2026-12-19)

## Problem

On Hyprland the palette's translucent pane showed the windows behind it sharp, so result rows were unreadable. A Hyprland layer rule with `blur = true` matching the palette changed nothing, even though other effects of the same rule (`no_screen_share`) applied.

## Root cause

Two layers of the stack decide the blur, and the client wins:

- MyGo makes the palette a gtk4-layer-shell surface. Hyprland blurs layer surfaces only when asked, never by its window decoration settings.
- GTK 4.22 and later bind `ext-background-effect-v1` for every surface and send the area to blur, computed from CSS `backdrop-filter` blurs in the frame. Hyprland follows that area over its own layer rules (`CLayerSurface::shouldBlur`), so a surface that asks for no blur gets none.
- MyGo ignored `WindowOptions.Vibrancy` on Linux, so the palette, which asks for `VibrancyGlass`, sent an empty area.

## Contract

- The palette asks for its blur through `Vibrancy`; MyGo's Linux backend turns that into a `backdrop-filter` blur cut to `CornerRadius` on a transparent toplevel. This works on any compositor that speaks the protocol, not only Hyprland.
- Linux shows no material of its own: `ui.Context.Vibrancy` stays false and the pane keeps drawing its fill, because the compositor's blur has no tint.
- The Hyprland module's layer rule (`nevermind-glass`) remains for GTK before 4.22, where it is the only way to blur a layer.

## Verification

- Probe that separates "rule does not match" from "blur is refused": give the rule `no_screen_share = true`; a matching rule turns the palette black in `grim`.
- Before/after on Hyprland 0.57.2 with GTK 4.24.2, over a terminal of fixed text, with the palette's query set to a built-in command.
