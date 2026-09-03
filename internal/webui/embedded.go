//go:build webui

package webui

import (
	"embed"
	"io/fs"
)

// embedded contains the production Vite output copied here by scripts/build.sh.
// The directory intentionally does not exist in a normal source checkout.
//
//go:embed dist
var embedded embed.FS

func Assets() (fs.FS, bool, error) {
	assets, err := fs.Sub(embedded, "dist")
	return assets, true, err
}
