//go:build !cgo && !js

package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "demo: Gio's window needs cgo; build with CGO_ENABLED=1 and a C compiler, or build for js/wasm")
	os.Exit(1)
}
