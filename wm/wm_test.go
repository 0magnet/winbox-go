package wm

import (
	"math"
	"testing"
	"time"
)

// recorder is a Surface that keeps what it was told.
type recorder struct {
	places  int
	sizes   int
	classes map[string]bool
	removed bool
	full    bool
}

func (r *recorder) Place(*Window, float64, float64) { r.places++ }
func (r *recorder) Size(*Window, float64, float64)  { r.sizes++ }
func (r *recorder) Class(_ *Window, name string, on bool) {
	if r.classes == nil {
		r.classes = map[string]bool{}
	}
	r.classes[name] = on
}
func (r *recorder) Raise(*Window, int)      {}
func (r *recorder) Remove(*Window)          { r.removed = true }
func (r *recorder) FullscreenEnter(*Window) { r.full = true }
func (r *recorder) FullscreenExit()         { r.full = false }
func (r *recorder) FullscreenActive() bool  { return r.full }

func newManager() *Manager { return NewManager(1000, 800) }

func at(ms int64) time.Time { return time.UnixMilli(ms) }

func TestUnitResolve(t *testing.T) {
	cases := []struct {
		u            Unit
		base, extent float64
		want         float64
	}{
		{Px(240), 1000, 100, 240},
		{Pct(50), 1000, 0, 500},
		{Pct(33), 1000, 0, 330},
		{Pct(12.5), 801, 0, 100},
		{Center, 1000, 200, 400},
		{Center, 1000, 0, 500},
		{Center, 100, 300, -99},
		{Right, 1000, 200, 800},
		{Bottom, 800, 600, 200},
	}
	for _, c := range cases {
		if got := c.u.Resolve(c.base, c.extent); got != c.want {
			t.Errorf("%+v.Resolve(%v, %v) = %v, want %v", c.u, c.base, c.extent, got, c.want)
		}
	}
}

func TestUnitGiven(t *testing.T) {
	for _, u := range []Unit{{}, Px(0)} {
		if u.Given() {
			t.Errorf("%+v should not be given", u)
		}
	}
	for _, u := range []Unit{Px(1), Pct(0), Center, Right} {
		if !u.Given() {
			t.Errorf("%+v should be given", u)
		}
	}
	if !(Unit{}).Unset() || Px(0).Unset() {
		t.Error("Unset is only the zero value")
	}
}

func TestOpenDefaultsToHalfTheViewport(t *testing.T) {
	m := newManager()
	w := m.Open(nil, nil)
	if w.Width != 500 || w.Height != 400 || w.X != 0 || w.Y != 0 {
		t.Errorf("got %vx%v at %v,%v", w.Width, w.Height, w.X, w.Y)
	}
	if w.ID != "winbox-1" || w.Header != 35 || w.MinWidth != 150 || w.MinHeight != 35 {
		t.Errorf("defaults: %+v", w)
	}
	if !w.Focused || w.Frame() != (Rect{0, 0, 500, 400}) {
		t.Errorf("frame %v focused %v", w.Frame(), w.Focused)
	}
}

func TestOpenCentersAModalWindow(t *testing.T) {
	m := newManager()
	w := m.Open(&Options{Modal: true, Width: Px(400), Height: Px(200)}, nil)
	if w.X != 300 || w.Y != 300 {
		t.Errorf("modal at %v,%v", w.X, w.Y)
	}
}

func TestOpenAutosizeClampsTheContent(t *testing.T) {
	m := newManager()
	w := m.Open(&Options{Autosize: true, ContentWidth: 2000, ContentHeight: 10, Border: 2}, nil)
	if w.Width != 1000 || w.Height != 10+35+2+1 {
		t.Errorf("autosize %vx%v", w.Width, w.Height)
	}
}

func TestOpenRespectsTheViewportOffsets(t *testing.T) {
	m := newManager()
	w := m.Open(&Options{X: Right, Width: Pct(40), Height: Pct(60), Top: Px(60), Bottom: Px(60)}, nil)
	if w.Width != 400 || w.Height != 408 || w.X != 600 || w.Y != 60 {
		t.Errorf("got %vx%v at %v,%v", w.Width, w.Height, w.X, w.Y)
	}
	w.Maximize()
	if f := w.Frame(); f != (Rect{0, 60, 1000, 680}) {
		t.Errorf("maximized into %v", f)
	}
}

func TestFocusMovesToTheFrontAndBlursTheLast(t *testing.T) {
	m := newManager()
	a := m.Open(nil, nil)
	b := m.Open(nil, nil)
	if a.Focused || !b.Focused || b.Index <= a.Index {
		t.Fatalf("after open: a %v/%d b %v/%d", a.Focused, a.Index, b.Focused, b.Index)
	}
	var blurred, focused bool
	b.OnBlur = func(*Window) { blurred = true }
	a.OnFocus = func(*Window) { focused = true }
	a.Focus()
	if !blurred || !focused || m.Focused() != a || m.Stack()[1] != a || a.Index <= b.Index {
		t.Errorf("focus did not move: %v %v", blurred, focused)
	}
	if z := m.ZOrder(); z[1] != a {
		t.Error("z order does not follow the index")
	}
	m.BlurFocused()
	if m.Focused() != nil {
		t.Error("BlurFocused left a window focused")
	}
}

func TestMinimizeStacksAlongTheBottom(t *testing.T) {
	m := newManager()
	a := m.Open(nil, nil)
	b := m.Open(nil, nil)
	a.Minimize()
	b.Minimize()
	fa, fb := a.Frame(), b.Frame()
	if fa != (Rect{0, 765, 251, 35}) || fb != (Rect{250, 765, 251, 35}) {
		t.Errorf("min stack %v %v", fa, fb)
	}
	if m.Focused() != nil && m.Focused().Min {
		t.Error("a minimized window kept focus")
	}
	a.Restore()
	if a.Min || a.Frame() != (Rect{0, 0, 500, 400}) || b.Frame().X != 0 {
		t.Errorf("restore: %v, b %v", a.Frame(), b.Frame())
	}
}

func TestParkingSetsMinBeforeTheCallbacksRun(t *testing.T) {
	m := newManager()
	w := m.Open(nil, nil)
	var sawMin, sawMax bool
	w.OnResize = func(w *Window, _, _ float64) {
		sawMin = sawMin || w.Min
		sawMax = sawMax || w.Max
	}
	w.Minimize()
	w.Restore()
	w.Maximize()
	if !sawMin || !sawMax {
		t.Errorf("callbacks saw min %v max %v", sawMin, sawMax)
	}
	if w.Width != 500 || w.Height != 400 {
		t.Errorf("stored size changed to %vx%v", w.Width, w.Height)
	}
}

func TestMaximizeAndRestoreKeepTheGeometry(t *testing.T) {
	m := newManager()
	w := m.Open(&Options{X: Px(10), Y: Px(20), Width: Px(300), Height: Px(200)}, nil)
	w.Maximize()
	if w.Frame() != (Rect{0, 0, 1000, 800}) || !w.Max {
		t.Fatalf("max frame %v", w.Frame())
	}
	w.Restore()
	if w.Frame() != (Rect{10, 20, 300, 200}) || w.Max {
		t.Errorf("restored frame %v", w.Frame())
	}
}

func TestDragMovesWithinTheViewport(t *testing.T) {
	m := newManager()
	w := m.Open(&Options{X: Px(100), Y: Px(100), Width: Px(300), Height: Px(200)}, nil)
	if !w.Press(PartTitle, 150, 110, at(1000)) {
		t.Fatal("press did not start a drag")
	}
	w.GrabMove(200, 160)
	if w.X != 150 || w.Y != 150 {
		t.Errorf("moved to %v,%v", w.X, w.Y)
	}
	w.GrabMove(5000, 5000)
	if w.X != 700 || w.Y != 600 {
		t.Errorf("clamped to %v,%v", w.X, w.Y)
	}
	w.GrabMove(-5000, -5000)
	if w.X != 0 || w.Y != 0 {
		t.Errorf("clamped to %v,%v", w.X, w.Y)
	}
	w.GrabEnd()
	w.GrabMove(100, 100)
	if w.X != 0 {
		t.Error("moved after GrabEnd")
	}
}

func TestOverflowLetsTheWindowLeaveTheViewport(t *testing.T) {
	m := newManager()
	w := m.Open(&Options{Width: Px(300), Height: Px(200), Overflow: true}, nil)
	w.Press(PartTitle, 0, 0, at(1000))
	w.GrabMove(-5000, 5000)
	if w.X != 30-300 || w.Y != 800-35 {
		t.Errorf("overflow clamp %v,%v", w.X, w.Y)
	}
}

func TestNoMoveStopsTheDrag(t *testing.T) {
	m := newManager()
	w := m.Open(&Options{Class: []string{"no-move"}}, nil)
	w.Press(PartTitle, 0, 0, at(1000))
	w.GrabMove(50, 50)
	if w.X != 0 || w.Y != 0 {
		t.Error("a no-move window moved")
	}
}

func TestResizeFromEveryHandle(t *testing.T) {
	cases := []struct {
		p          Part
		dx, dy     float64
		x, y, w, h float64
	}{
		{PartE, 50, 50, 100, 100, 350, 200},
		{PartS, 50, 50, 100, 100, 300, 250},
		{PartSE, 50, 50, 100, 100, 350, 250},
		{PartW, 50, 50, 150, 100, 250, 200},
		{PartN, 50, 50, 100, 150, 300, 150},
		{PartNW, -50, -50, 50, 50, 350, 250},
		{PartNE, 50, -50, 100, 50, 350, 250},
		{PartSW, -50, 50, 50, 100, 350, 250},
	}
	for _, c := range cases {
		m := newManager()
		w := m.Open(&Options{X: Px(100), Y: Px(100), Width: Px(300), Height: Px(200)}, nil)
		w.Press(c.p, 500, 500, at(1000))
		w.GrabMove(500+c.dx, 500+c.dy)
		if w.X != c.x || w.Y != c.y || w.Width != c.w || w.Height != c.h {
			t.Errorf("%v: got %v,%v %vx%v", c.p, w.X, w.Y, w.Width, w.Height)
		}
		if f := w.Frame(); f != (Rect{c.x, c.y, c.w, c.h}) {
			t.Errorf("%v: frame %v", c.p, f)
		}
	}
}

func TestResizeIsClampedByMinMaxAndTheViewport(t *testing.T) {
	m := newManager()
	w := m.Open(&Options{X: Px(100), Y: Px(100), Width: Px(300), Height: Px(200), MaxWidth: Px(400)}, nil)
	w.Press(PartSE, 0, 0, at(1000))
	w.GrabMove(-1000, -1000)
	if w.Width != 150 || w.Height != 35 {
		t.Errorf("min clamp %vx%v", w.Width, w.Height)
	}
	w.GrabEnd()
	w.Press(PartSE, 0, 0, at(5000))
	w.GrabMove(5000, 5000)
	if w.Width != 400 || w.Height != 700 {
		t.Errorf("max clamp %vx%v", w.Width, w.Height)
	}
}

func TestDraggingAMaximizedWindowRestoresIt(t *testing.T) {
	m := newManager()
	w := m.Open(&Options{Width: Px(300), Height: Px(200)}, nil)
	w.Maximize()
	w.Press(PartTitle, 500, 10, at(1000))
	w.GrabMove(520, 40)
	if w.Max || w.Width != 300 {
		t.Errorf("still maximized: %v %v", w.Max, w.Width)
	}
	if want := 1000.0/2 - 150 + 20; w.X != want || w.Y != 30 {
		t.Errorf("restored at %v,%v want %v,30", w.X, w.Y, want)
	}
}

func TestDoublePressOnTheTitleToggleMaximize(t *testing.T) {
	m := newManager()
	w := m.Open(nil, nil)
	w.Press(PartTitle, 10, 10, at(1000))
	if w.Press(PartTitle, 10, 10, at(1200)) || !w.Max {
		t.Fatal("double press did not maximize")
	}
	w.Press(PartTitle, 10, 10, at(5000))
	w.Press(PartTitle, 10, 10, at(5100))
	if w.Max {
		t.Error("double press did not restore")
	}
	w.AddClass("no-max")
	w.Press(PartTitle, 10, 10, at(9000))
	w.Press(PartTitle, 10, 10, at(9100))
	if w.Max {
		t.Error("no-max window maximized")
	}
}

func TestPressOnAMinimizedTitleRestores(t *testing.T) {
	m := newManager()
	w := m.Open(nil, nil)
	w.Minimize()
	if w.Press(PartTitle, 0, 0, at(1000)) || w.Min {
		t.Error("press on a minimized window did not restore it")
	}
}

func TestDockReservesItsStrip(t *testing.T) {
	m := newManager()
	left := m.Open(&Options{Dock: EdgeLeft, DockSize: Px(200), X: Px(50), Y: Px(60), Width: Px(300), Height: Px(250)}, nil)
	if left.Frame() != (Rect{0, 0, 200, 800}) || left.Docked() != EdgeLeft {
		t.Fatalf("dock frame %v", left.Frame())
	}
	bottom := m.Open(&Options{Dock: EdgeBottom, DockSize: Px(100)}, nil)
	if bottom.Frame() != (Rect{200, 700, 800, 100}) {
		t.Errorf("bottom dock %v", bottom.Frame())
	}
	if m.ContentBox() != (Rect{200, 0, 800, 700}) {
		t.Errorf("content box %v", m.ContentBox())
	}
	w := m.Open(nil, nil)
	w.Maximize()
	if w.Frame() != (Rect{200, 0, 800, 700}) {
		t.Errorf("maximized beside docks %v", w.Frame())
	}
	w.Minimize()
	if w.Frame().Y != 700-35 || w.Frame().X != 200 {
		t.Errorf("minimized above the dock %v", w.Frame())
	}
	left.Undock()
	if left.Frame() != (Rect{50, 60, 300, 250}) {
		t.Errorf("undocked to %v", left.Frame())
	}
	if bottom.Frame() != (Rect{0, 700, 1000, 100}) {
		t.Errorf("bottom dock did not take the space %v", bottom.Frame())
	}
}

func TestOverlayDockReservesNothing(t *testing.T) {
	m := newManager()
	m.Open(&Options{Dock: EdgeRight, DockSize: Pct(25), DockMode: DockOverlay}, nil)
	if m.ContentBox() != (Rect{0, 0, 1000, 800}) {
		t.Errorf("overlay reserved %v", m.ContentBox())
	}
}

func TestDockHandleSetsTheThickness(t *testing.T) {
	m := newManager()
	d := m.Open(&Options{Dock: EdgeLeft, DockSize: Px(200), MinWidth: Px(120)}, nil)
	if d.HandleLive(PartW) || !d.HandleLive(PartE) {
		t.Error("wrong live handle")
	}
	d.Press(PartE, 200, 300, at(1000))
	d.GrabMove(260, 300)
	if d.DockThickness() != 260 || d.Frame().W != 260 {
		t.Errorf("thickness %v", d.DockThickness())
	}
	d.GrabMove(0, 300)
	if d.DockThickness() != 120 {
		t.Errorf("clamped thickness %v", d.DockThickness())
	}
	d.GrabEnd()
	d.Press(PartTitle, 50, 10, at(5000))
	d.GrabMove(60, 20)
	if d.Docked() != EdgeNone {
		t.Error("dragging the title did not undock")
	}
}

func TestToggleDockPicksTheNearestEdge(t *testing.T) {
	m := newManager()
	w := m.Open(&Options{X: Px(800), Y: Px(300), Width: Px(150), Height: Px(100)}, nil)
	w.ToggleDock()
	if w.Docked() != EdgeRight || w.DockThickness() != 150 {
		t.Errorf("docked %v %v", w.Docked(), w.DockThickness())
	}
	w.ToggleDock()
	if w.Docked() != EdgeNone || w.Frame() != (Rect{800, 300, 150, 100}) {
		t.Errorf("undocked %v %v", w.Docked(), w.Frame())
	}
}

func TestCloseCanBeVetoedAndIsIdempotent(t *testing.T) {
	m := newManager()
	r := &recorder{}
	a := m.Open(nil, nil)
	w := m.Open(nil, r)
	w.OnClose = func(_ *Window, force bool) bool { return !force }
	if !w.Close(false) || len(m.Stack()) != 2 {
		t.Fatal("veto ignored")
	}
	if w.Close(true) || len(m.Stack()) != 1 || !r.removed || !w.Closed() {
		t.Fatal("forced close failed")
	}
	if !a.Focused {
		t.Error("focus did not move on")
	}
	if w.Close(true) {
		t.Error("second close")
	}
}

func TestHideAndShowGiveTheDockStripBack(t *testing.T) {
	m := newManager()
	d := m.Open(&Options{Dock: EdgeTop, DockSize: Px(100)}, nil)
	d.Hide()
	if m.ContentBox().Y != 0 || !d.Hidden || d.Hit(10, 10) != PartNone {
		t.Error("a hidden dock reserved space")
	}
	d.Show()
	if m.ContentBox().Y != 100 {
		t.Error("a shown dock reserved nothing")
	}
}

func TestFullscreenTogglesThroughTheSurface(t *testing.T) {
	m := newManager()
	r := &recorder{}
	w := m.Open(nil, r)
	w.Fullscreen()
	if !r.full || !w.Full || m.FullscreenWindow() != w {
		t.Fatal("fullscreen not entered")
	}
	if hw, p := m.HitTest(999, 799); hw != w || p != PartBody {
		t.Error("fullscreen window does not own the pointer")
	}
	w.Fullscreen()
	if r.full || w.Full {
		t.Fatal("fullscreen not left")
	}
	w.Fullscreen()
	if !m.KeyPress(KeyEscape) || r.full || m.FullscreenWindow() != nil {
		t.Error("escape did not leave fullscreen")
	}
	if m.KeyPress(KeyEscape) {
		t.Error("escape with nothing in fullscreen")
	}
}

func TestSurfaceSeesTheClasses(t *testing.T) {
	m := newManager()
	r := &recorder{}
	w := m.Open(nil, r)
	if !r.classes["focus"] || r.places == 0 || r.sizes == 0 {
		t.Errorf("surface %+v", r)
	}
	w.Minimize()
	if !r.classes["min"] || !w.HasClass("min") {
		t.Error("min class")
	}
	w.Restore()
	if r.classes["min"] || w.HasClass("min") {
		t.Error("min class kept")
	}
	w.ToggleClass("no-max")
	if !w.HasClass("no-max") {
		t.Error("toggle")
	}
}

func TestHitFindsEveryPart(t *testing.T) {
	m := newManager()
	w := m.Open(&Options{X: Px(100), Y: Px(100), Width: Px(300), Height: Px(200), Border: 4, DockButton: true}, nil)
	cases := []struct {
		x, y float64
		p    Part
	}{
		{50, 50, PartNone},
		{120, 110, PartTitle},
		{200, 200, PartBody},
		{101, 290, PartFrame},
		{385, 110, PartClose},
		{355, 110, PartFull},
		{325, 110, PartMax},
		{295, 110, PartMin},
		{265, 110, PartDock},
		{200, 97, PartN},
		{200, 305, PartS},
		{95, 200, PartW},
		{405, 200, PartE},
		{97, 97, PartNW},
		{403, 97, PartNE},
		{405, 305, PartSE},
		{95, 305, PartSW},
	}
	for _, c := range cases {
		if got := w.Hit(c.x, c.y); got != c.p {
			t.Errorf("hit %v,%v = %v, want %v", c.x, c.y, got, c.p)
		}
	}
	w.Maximize()
	if got := w.Hit(500, 799); got != PartBody {
		t.Errorf("maximized body %v", got)
	}
	w.Restore()
	w.AddClass("no-resize")
	if got := w.Hit(200, 305); got != PartNone {
		t.Errorf("no-resize handle %v", got)
	}
	w.AddClass("no-header")
	if got := w.Hit(120, 110); got != PartBody {
		t.Errorf("no-header %v", got)
	}
}

func TestMinimizedControls(t *testing.T) {
	m := newManager()
	w := m.Open(nil, nil)
	w.Minimize()
	got := w.Controls()
	if len(got) != 2 || got[0] != PartMax || got[1] != PartClose {
		t.Errorf("minimized controls %v", got)
	}
}

func TestHitTestTakesTheTopmostAndStopsAtAModal(t *testing.T) {
	m := newManager()
	a := m.Open(&Options{Width: Px(400), Height: Px(400)}, nil)
	b := m.Open(&Options{X: Px(200), Y: Px(200), Width: Px(400), Height: Px(400)}, nil)
	if w, _ := m.HitTest(300, 300); w != b {
		t.Error("not the topmost")
	}
	a.Focus()
	if w, _ := m.HitTest(300, 300); w != a {
		t.Error("focus did not raise for hit testing")
	}
	modal := m.Open(&Options{Modal: true, Width: Px(200), Height: Px(100)}, nil)
	if w, p := m.HitTest(10, 10); w != modal || p != PartBackdrop {
		t.Errorf("modal backdrop %v %v", w, p)
	}
	if _, p := m.HitTest(500, 360); p != PartFrame {
		t.Errorf("modal title bar %v", p)
	}
}

func TestPointerEventsDriveTheWindows(t *testing.T) {
	m := newManager()
	w := m.Open(&Options{X: Px(100), Y: Px(100), Width: Px(300), Height: Px(200)}, nil)
	other := m.Open(&Options{X: Px(600), Y: Px(500), Width: Px(200), Height: Px(100)}, nil)

	m.PointerDown(150, 110, at(1000))
	if !w.Focused || m.Grabbing() != w {
		t.Fatal("press on the title did not grab")
	}
	m.PointerMove(250, 210)
	m.PointerUp(250, 210)
	if w.X != 200 || w.Y != 200 || m.Grabbing() != nil {
		t.Errorf("drag ended at %v,%v", w.X, w.Y)
	}

	m.PointerDown(5, 5, at(3000))
	if m.Focused() != nil {
		t.Error("press on nothing kept focus")
	}

	m.PointerDown(650, 550, at(4000))
	if !other.Focused {
		t.Error("press on a body did not focus")
	}

	// A button clicks only if the release lands on it.
	r := w.ControlRect(PartMax)
	m.PointerDown(r.X+5, r.Y+5, at(5000))
	m.PointerUp(0, 0)
	if w.Max {
		t.Error("released off the button but it clicked")
	}
	m.PointerDown(r.X+5, r.Y+5, at(6000))
	m.PointerUp(r.X+6, r.Y+6)
	if !w.Max || !w.Focused {
		t.Error("max button did not maximize and focus")
	}
	r = w.ControlRect(PartMin)
	m.PointerDown(r.X+5, r.Y+5, at(7000))
	m.PointerUp(r.X+5, r.Y+5)
	if !w.Min {
		t.Error("min button")
	}
	r = w.ControlRect(PartClose)
	m.PointerDown(r.X+5, r.Y+5, at(8000))
	m.PointerUp(r.X+5, r.Y+5)
	if !w.Closed() || len(m.Stack()) != 1 {
		t.Error("close button")
	}
}

func TestViewportChangeMovesTheDocksAndTheMinRow(t *testing.T) {
	m := newManager()
	d := m.Open(&Options{Dock: EdgeRight, DockSize: Px(100), MinWidth: Px(80)}, nil)
	w := m.Open(nil, nil)
	w.Minimize()
	m.SetViewport(1200, 900)
	if d.Frame() != (Rect{1100, 0, 100, 900}) {
		t.Errorf("dock after resize %v", d.Frame())
	}
	if w.Frame().Y != 900-35 {
		t.Errorf("min row after resize %v", w.Frame())
	}
	m.SetViewport(math.Max(500, 0), 400)
	if d.Frame().X != 400 {
		t.Errorf("dock after shrink %v", d.Frame())
	}
}

func TestPartNames(t *testing.T) {
	if PartTitle.String() != "drag" || PartSE.String() != "se" || Part(200).String() != "unknown" {
		t.Error("part names")
	}
	if !PartNW.Handle() || PartTitle.Handle() || !PartClose.Button() || PartBody.Button() {
		t.Error("part kinds")
	}
	if EdgeLeft.String() != "left" || EdgeNone.String() != "none" || !EdgeTop.Vertical() {
		t.Error("edge names")
	}
}
