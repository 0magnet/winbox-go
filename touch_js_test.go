//go:build js && wasm

package winbox

import (
	"syscall/js"
	"testing"
)

// A grab follows the finger that began it, wherever it stands among touches.
func TestTouchOfFindsTheFingerByItsIdentifier(t *testing.T) {
	touches := js.ValueOf([]any{
		map[string]any{"identifier": 4, "pageX": 40},
		map[string]any{"identifier": 7, "pageX": 70},
	})
	if got := touchOf(touches, 7); !got.Truthy() || got.Get("pageX").Int() != 70 {
		t.Errorf("finger 7 is %v, want the one at 70", got)
	}
	if got := touchOf(touches, 5); got.Truthy() {
		t.Errorf("finger 5 is %v, want none", got)
	}
	if got := touchOf(js.Undefined(), 4); got.Truthy() {
		t.Errorf("no touches gave %v", got)
	}
}
