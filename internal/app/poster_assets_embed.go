//go:build !js

package app

import "embed"

// Desktop builds keep the poster artwork and subset fonts inside the native
// executable so invite poster generation works fully offline. The browser
// build loads the same files lazily from web/chunks/poster/ instead.
//
//go:embed assets/poster/poster_pc.jpg
//go:embed assets/poster/poster_export.jpg
//go:embed assets/poster/poster_phone_editor.jpg
//go:embed assets/poster/poster_phone_code.jpg
//go:embed assets/poster/NotoSansSC-Regular-subset.ttf
//go:embed assets/poster/NotoSansSC-Medium-subset.ttf
//go:embed assets/poster/NotoSansSC-Bold-subset.ttf
//go:embed assets/poster/NotoSansSC-Black-subset.ttf
//go:embed assets/poster/OFL.txt
var posterAssetFS embed.FS

func readPosterAsset(name string) ([]byte, error) {
	if name == "assets/icon.png" {
		// Reuse the brand icon already embedded by icon_embed_other.go instead
		// of storing a second copy of the 157 KB PNG in the desktop executable.
		return iconPNG, nil
	}
	return posterAssetFS.ReadFile(name)
}
