# rune:ui examples

Run the headless layout demo from the repository root.

```sh
go run ./cmd/runescript run examples/ui/layout.rsc
```

## Linux OpenGL preview

Run the desktop demo from a graphical Linux session with X11 or XWayland and a working OpenGL/GLX driver. Press Escape or close the window to exit.

```sh
CGO_ENABLED=1 go run -tags runescript_ui_gl ./cmd/runescript run examples/ui/desktop.rsc
```

Native builds use the same system OpenGL presenter.

```sh
go run ./cmd/runescript build --target native --arch x86-64 -o /tmp/rune-ui-demo examples/ui/desktop.rsc
/tmp/rune-ui-demo
```

Use `--arch x86` for ELF32 with a multilib C toolchain. Builds that include the desktop presenter need the OpenGL and X11 headers. At runtime the presenter loads `libGL.so.1` and `libX11.so.6` for the executable's architecture and raises a RuneScript `Error` when the OpenGL library or a usable context is unavailable.

On Arch Linux with Mesa, install the runtime and headers with:

```sh
sudo pacman -Syu libglvnd mesa libx11
```

For 32-bit executables, enable Arch's multilib repository and install the matching libraries.

```sh
sudo pacman -Syu lib32-libglvnd lib32-mesa lib32-libx11
```

Verify the graphics session with `glxinfo -B` from the `mesa-utils` package. [Arch libglvnd](https://archlinux.org/packages/extra/x86_64/libglvnd/) · [32-bit libglvnd](https://archlinux.org/packages/multilib/x86_64/lib32-libglvnd/) · [32-bit Mesa](https://archlinux.org/packages/multilib/x86_64/lib32-mesa/)

The workspace uses PascalCase template components and a root stylesheet. Click either field to type, press Tab to switch fields, click Save or press Enter to update the status, and click the icon button to reset. Scroll over the topic or tag list to change its visible items. OpenGL presents the RuneScript renderer’s frame and scales it on window resize. [Template and component guide](../../docs/guide/53-rune-ui.md)
