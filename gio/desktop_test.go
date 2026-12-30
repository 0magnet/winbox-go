package winboxgio

import (
	"image"
	"testing"

	"github.com/0magnet/gio/f32"
	"github.com/0magnet/gio/io/event"
	"github.com/0magnet/gio/io/input"
	"github.com/0magnet/gio/io/key"
	"github.com/0magnet/gio/io/pointer"
	"github.com/0magnet/gio/layout"
	"github.com/0magnet/gio/op"
	"github.com/0magnet/gio/op/clip"
	"github.com/0magnet/gio/unit"

	"github.com/0magnet/winbox-go/wm"
)

// frame lays the desktop out once through the router, as a window would.
func frame(r *input.Router, d *Desktop, ops *op.Ops) {
	ops.Reset()
	gtx := layout.Context{
		Ops:         ops,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(1000, 800)),
		Source:      r.Source(),
	}
	d.Layout(gtx)
	r.Frame(ops)
}

func press(x, y float32) pointer.Event {
	return pointer.Event{Kind: pointer.Press, Position: f32.Pt(x, y), Buttons: pointer.ButtonPrimary, Source: pointer.Mouse}
}

func TestPointerEventsMoveAndClickWindows(t *testing.T) {
	d := NewDesktop(1000, 800)
	var contentPresses int
	tag := new(int)
	w := d.Open(&Options{
		Options: wm.Options{Title: "one", X: wm.Px(100), Y: wm.Px(100), Width: wm.Px(300), Height: wm.Px(200)},
		Content: func(gtx layout.Context) layout.Dimensions {
			for {
				ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press})
				if !ok {
					break
				}
				if _, ok := ev.(pointer.Event); ok {
					contentPresses++
				}
			}
			event.Op(gtx.Ops, tag)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		},
	})
	other := d.Open(&Options{Options: wm.Options{Title: "two", X: wm.Px(600), Y: wm.Px(500), Width: wm.Px(200), Height: wm.Px(150)}})

	var r input.Router
	var ops op.Ops
	frame(&r, d, &ops)

	// Drag the title bar.
	r.Queue(press(150, 110),
		pointer.Event{Kind: pointer.Move, Position: f32.Pt(250, 210), Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
		pointer.Event{Kind: pointer.Release, Position: f32.Pt(250, 210), Source: pointer.Mouse})
	frame(&r, d, &ops)
	if w.X != 200 || w.Y != 200 || !w.Focused {
		t.Fatalf("title drag left the window at %v,%v focused %v", w.X, w.Y, w.Focused)
	}

	// A press on the body reaches the content and focuses the window.
	other.Focus()
	frame(&r, d, &ops)
	r.Queue(press(300, 300), pointer.Event{Kind: pointer.Release, Position: f32.Pt(300, 300), Source: pointer.Mouse})
	frame(&r, d, &ops)
	frame(&r, d, &ops)
	if contentPresses != 1 || !w.Focused {
		t.Errorf("content presses %d, focused %v", contentPresses, w.Focused)
	}

	// The close button.
	cr := w.ControlRect(wm.PartClose)
	cx, cy := float32(cr.X+5), float32(cr.Y+5)
	r.Queue(press(cx, cy), pointer.Event{Kind: pointer.Release, Position: f32.Pt(cx, cy), Source: pointer.Mouse})
	frame(&r, d, &ops)
	if !w.Closed() || len(d.Windows()) != 1 {
		t.Errorf("close button: closed %v, %d windows", w.Closed(), len(d.Windows()))
	}
}

func TestEscapeLeavesFullscreen(t *testing.T) {
	d := NewDesktop(1000, 800)
	w := d.Open(&Options{Options: wm.Options{Title: "full"}})
	var r input.Router
	var ops op.Ops
	frame(&r, d, &ops)
	w.Fullscreen()
	if d.Manager.FullscreenWindow() != w.Window {
		t.Fatal("not fullscreen")
	}
	frame(&r, d, &ops)
	r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	frame(&r, d, &ops)
	if d.Manager.FullscreenWindow() != nil || w.Full {
		t.Error("escape did not leave fullscreen")
	}
}

func TestViewportFollowsTheConstraints(t *testing.T) {
	d := NewDesktop(10, 10)
	dock := d.Open(&Options{Options: wm.Options{Dock: wm.EdgeRight, DockSize: wm.Px(200)}})
	var r input.Router
	var ops op.Ops
	frame(&r, d, &ops)
	if d.Manager.Width != 1000 || dock.Frame() != (wm.Rect{X: 800, Y: 0, W: 200, H: 800}) {
		t.Errorf("viewport %v, dock %v", d.Manager.Width, dock.Frame())
	}
	if !dock.DockButton {
		t.Error("the Gio renderer shows the dock button")
	}
}

func TestCursorFollowsThePart(t *testing.T) {
	d := NewDesktop(1000, 800)
	cases := map[wm.Part]pointer.Cursor{
		wm.PartN:     pointer.CursorNorthSouthResize,
		wm.PartE:     pointer.CursorEastWestResize,
		wm.PartSE:    pointer.CursorNorthWestSouthEastResize,
		wm.PartNE:    pointer.CursorNorthEastSouthWestResize,
		wm.PartClose: pointer.CursorPointer,
		wm.PartBody:  pointer.CursorDefault,
	}
	for p, want := range cases {
		d.hover = p
		if got := d.cursor(); got != want {
			t.Errorf("%v: cursor %v, want %v", p, got, want)
		}
	}
}

func TestSeeThroughBodyPassesThePointerUnder(t *testing.T) {
	d := NewDesktop(1000, 800)
	d.Open(&Options{
		Options:        wm.Options{Title: "panel", X: wm.Px(100), Y: wm.Px(100), Width: wm.Px(300), Height: wm.Px(200)},
		BodySeeThrough: true,
	})
	under := new(int)
	var presses []f32.Point
	var r input.Router
	var ops op.Ops
	draw := func() {
		ops.Reset()
		gtx := layout.Context{
			Ops:         &ops,
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(1000, 800)),
			Source:      r.Source(),
		}
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: under, Kinds: pointer.Press})
			if !ok {
				break
			}
			if e, ok := ev.(pointer.Event); ok {
				presses = append(presses, e.Position)
			}
		}
		// A sibling area under the desktop, as a terminal window lays its own out.
		area := clip.Rect{Max: image.Pt(1000, 800)}.Push(gtx.Ops)
		event.Op(gtx.Ops, under)
		area.Pop()
		d.Layout(gtx)
		r.Frame(&ops)
	}
	draw()
	// The body, then the title bar.
	r.Queue(press(250, 250), pointer.Event{Kind: pointer.Release, Position: f32.Pt(250, 250), Source: pointer.Mouse})
	draw()
	r.Queue(press(150, 110), pointer.Event{Kind: pointer.Release, Position: f32.Pt(150, 110), Source: pointer.Mouse})
	draw()
	draw()
	if len(presses) != 1 || presses[0] != f32.Pt(250, 250) {
		t.Errorf("presses under the desktop %v, want the body's only", presses)
	}
}

func TestHeaderButtonsTakeTheirPresses(t *testing.T) {
	d := NewDesktop(1000, 800)
	var pressed []string
	w := d.Open(&Options{
		Options: wm.Options{Title: "panel", X: wm.Px(100), Y: wm.Px(100), Width: wm.Px(400), Height: wm.Px(200), Header: 20},
		HeaderButtons: []HeaderButton{
			{Label: "DOCK", Faint: true},
			{Label: "↑", OnPress: func() { pressed = append(pressed, "up") }},
		},
	})
	var r input.Router
	var ops op.Ops
	frame(&r, d, &ops)
	at := w.HeaderButtons[1].at
	if at.W == 0 || w.HeaderButtons[0].at.X >= at.X {
		t.Fatalf("buttons drawn at %v and %v", w.HeaderButtons[0].at, at)
	}
	x, y := float32(at.X+at.W/2), float32(at.Y+at.H/2)
	r.Queue(press(x, y), pointer.Event{Kind: pointer.Release, Position: f32.Pt(x, y), Source: pointer.Mouse})
	frame(&r, d, &ops)
	if len(pressed) != 1 || w.X != 100 {
		t.Errorf("pressed %v, window at %v", pressed, w.X)
	}
	// The label takes no press: it is the title bar, which drags.
	l := w.HeaderButtons[0].at
	lx, ly := float32(l.X+l.W/2), float32(l.Y+l.H/2)
	r.Queue(press(lx, ly),
		pointer.Event{Kind: pointer.Move, Position: f32.Pt(lx+50, ly), Buttons: pointer.ButtonPrimary, Source: pointer.Mouse},
		pointer.Event{Kind: pointer.Release, Position: f32.Pt(lx+50, ly), Source: pointer.Mouse})
	frame(&r, d, &ops)
	if len(pressed) != 1 || w.X != 150 {
		t.Errorf("a drag on the label: pressed %v, window at %v", pressed, w.X)
	}
}

// A button with a picture of its own is told where it stands, and is pressed there.
func TestAHeaderButtonDrawsItsOwnPicture(t *testing.T) {
	d := NewDesktop(1000, 800)
	var at image.Rectangle
	pressed := 0
	d.Open(&Options{
		Options: wm.Options{Title: "panel", X: wm.Px(100), Y: wm.Px(100), Width: wm.Px(400), Height: wm.Px(200), Header: 20},
		HeaderButtons: []HeaderButton{
			{Draw: func(_ layout.Context, r image.Rectangle) { at = r }, OnPress: func() { pressed++ }},
			{Label: "DOCK", Faint: true},
		},
	})
	var r input.Router
	var ops op.Ops
	frame(&r, d, &ops)
	if at.Dx() != 20 || at.Min.Y != 100 || at.Dy() != 20 {
		t.Fatalf("drawn at %v", at)
	}
	x, y := float32(at.Min.X+at.Dx()/2), float32(at.Min.Y+at.Dy()/2)
	r.Queue(press(x, y), pointer.Event{Kind: pointer.Release, Position: f32.Pt(x, y), Source: pointer.Mouse})
	frame(&r, d, &ops)
	if pressed != 1 {
		t.Errorf("pressed %d times", pressed)
	}
}
