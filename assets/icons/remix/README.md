# Remix Icon (UI icon subset)

Source: <https://remixicon.com/> — npm package `remixicon@4.9.1`
(<https://registry.npmjs.org/remixicon/-/remixicon-4.9.1.tgz>).

Only the line-style SVG icons referenced by TileMCU's native `mygo/ui` interface
are copied here and embedded into the executable with `//go:embed`; they are
parsed once with `ui.ParseSVG` and rendered natively as vector masks. No icon
font, webview or runtime network access is involved. The application/brand
logo (`assets/icon.svg`) is unchanged and does not come from this pack.

The pack is distributed under the Remix Icon License v1.0; see `LICENSE` in
this directory. Do not remove this notice or the license when redistributing.