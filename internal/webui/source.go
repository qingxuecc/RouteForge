//go:build !webui

package webui

import "io/fs"

// Assets keeps ordinary go test/go run independent from generated frontend
// files. Release builds select embedded.go with the webui build tag.
func Assets() (fs.FS, bool, error) {
	return nil, false, nil
}
