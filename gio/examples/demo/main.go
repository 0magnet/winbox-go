//go:build cgo || js

// Demo for winbox-go's Gio renderer: the same windows as the browser demo,
// drawn by Gio, natively or in a browser canvas.
package main

import (
	"fmt"
	"image"
	"image/color"
	"log"
	"os"

	"github.com/0magnet/gio/app"
	"github.com/0magnet/gio/layout"
	"github.com/0magnet/gio/op"
	"github.com/0magnet/gio/op/clip"
	"github.com/0magnet/gio/op/paint"
	"github.com/0magnet/gio/unit"
	"github.com/0magnet/gio/widget"
	"github.com/0magnet/gio/widget/material"

	winboxgio "github.com/0magnet/winbox-go/gio"
	"github.com/0magnet/winbox-go/wm"
)

const lorem = "Lorem ipsum dolor sit amet, consetetur sadipscing elitr, sed diam nonumy eirmod tempor invidunt ut labore et dolore magna aliquyam erat, sed diam voluptua. At vero eos et accusam et justo duo dolores et ea rebum. Stet clita kasd gubergren, no sea takimata sanctus est Lorem ipsum dolor sit amet."

var (
	colorPage   = color.NRGBA{R: 0x0d, G: 0x11, B: 0x17, A: 0xff}
	colorButton = color.NRGBA{R: 0x00, G: 0x50, B: 0xff, A: 0xff}
	colorPink   = color.NRGBA{R: 0xff, G: 0x00, B: 0x5d, A: 0xff}
	colorViolet = color.NRGBA{R: 0x8e, G: 0x2d, B: 0xe2, A: 0xff}
)

func main() {
	go func() {
		w := new(app.Window)
		w.Option(app.Title("winbox-go on Gio"), app.Size(unit.Dp(1280), unit.Dp(800)))
		if err := run(w); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main()
}

// demo is the page behind the windows: a row of buttons that open more.
type demo struct {
	desk    *winboxgio.Desktop
	th      *material.Theme
	buttons []pageButton
	count   int
	docks   []*winboxgio.Window
}

type pageButton struct {
	label string
	click widget.Clickable
	run   func()
}

func run(w *app.Window) error {
	d := &demo{desk: winboxgio.NewDesktop(1280, 800)}
	d.th = d.desk.Theme
	d.addButtons()
	d.openInitial()

	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			d.layout(gtx)
			e.Frame(gtx.Ops)
		}
	}
}

func (d *demo) layout(gtx layout.Context) {
	paint.FillShape(gtx.Ops, colorPage, clip.Rect{Max: gtx.Constraints.Max}.Op())
	for i := range d.buttons {
		if d.buttons[i].click.Clicked(gtx) {
			d.buttons[i].run()
		}
	}
	layout.UniformInset(unit.Dp(40)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := material.H4(d.th, "winbox-go on Gio")
				l.Color = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
				return l.Layout(gtx)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
			layout.Rigid(d.layoutButtons),
		)
	})
	d.desk.Layout(gtx)
}

func (d *demo) layoutButtons(gtx layout.Context) layout.Dimensions {
	children := make([]layout.FlexChild, 0, 2*len(d.buttons))
	for i := range d.buttons {
		b := &d.buttons[i]
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			btn := material.Button(d.th, &b.click, b.label)
			btn.Background = colorButton
			btn.TextSize = unit.Sp(14)
			return btn.Layout(gtx)
		}), layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout))
	}
	return layout.Flex{}.Layout(gtx, children...)
}

func (d *demo) addButtons() {
	add := func(label string, fn func()) {
		d.buttons = append(d.buttons, pageButton{label: label, run: fn})
	}
	add("Basic Window", func() {
		d.count++
		d.desk.Open(&winboxgio.Options{
			Options: wm.Options{
				Title: fmt.Sprintf("Window #%d", d.count),
				X:     wm.Px(float64(30 + d.count*30)), Y: wm.Px(float64(30 + d.count*30)),
			},
			Content: d.text(lorem),
		})
	})
	add("Modal", func() {
		d.desk.Open(&winboxgio.Options{
			Options: wm.Options{Title: "Modal Window", Modal: true},
			Content: d.text(lorem),
		})
	})
	add("Popup", func() {
		d.desk.Open(&winboxgio.Options{
			Options: wm.Options{
				Title: "Popup (no controls)",
				Class: []string{"no-min", "no-max", "no-full", "no-resize", "no-move", "no-dock"},
				X:     wm.Center, Y: wm.Center, Width: wm.Px(340), Height: wm.Px(160),
			},
			Content: d.text("A fixed popup. Only closable."),
		})
	})
	add("Dock Left", func() {
		d.docks = append(d.docks, d.desk.Open(&winboxgio.Options{
			Options: wm.Options{
				Title: "Docked left", Dock: wm.EdgeLeft, DockSize: wm.Px(260), MinWidth: wm.Px(120),
			},
			Content: d.text("Reserving 260px. " + lorem),
		}))
	})
	add("Dock Bottom", func() {
		d.docks = append(d.docks, d.desk.Open(&winboxgio.Options{
			Options: wm.Options{
				Title: "Docked bottom", Dock: wm.EdgeBottom, DockSize: wm.Px(180), MinHeight: wm.Px(80),
			},
			Content: d.text("Minimize a window: it stacks above this, not under it."),
		}))
	})
	add("Dock Right (overlay)", func() {
		d.docks = append(d.docks, d.desk.Open(&winboxgio.Options{
			Options: wm.Options{
				Title: "Docked right (overlay)", Dock: wm.EdgeRight, DockSize: wm.Pct(25), DockMode: wm.DockOverlay,
			},
			Content: d.text("Reserves nothing: maximize covers it. " + lorem),
		}))
	})
	add("Undock All", func() {
		for _, w := range d.docks {
			w.Undock()
		}
	})
}

func (d *demo) openInitial() {
	d.desk.Open(&winboxgio.Options{
		Options: wm.Options{Title: "WinBox in Go", X: wm.Center, Y: wm.Center, Width: wm.Px(520)},
		Content: d.text("Hello from Go! " + lorem),
	})

	var clicks widget.Clickable
	n := 0
	d.desk.Open(&winboxgio.Options{
		Options: wm.Options{Title: "Counter", X: wm.Px(60), Y: wm.Px(170), Width: wm.Px(300), Height: wm.Px(200)},
		Content: func(gtx layout.Context) layout.Dimensions {
			for clicks.Clicked(gtx) {
				n++
			}
			return layout.UniformInset(unit.Dp(14)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(material.Body1(d.th, fmt.Sprintf("Clicked %d times. The button gets the press; the window manager only raises the window.", n)).Layout),
					layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
					layout.Rigid(material.Button(d.th, &clicks, "Click me").Layout),
				)
			})
		},
	})

	editor := &widget.Editor{}
	editor.SetText("Type here. The window hands the key focus to this editor when it is focused.")
	d.desk.Open(&winboxgio.Options{
		Options:       wm.Options{Title: "Editor (gradient title)", X: wm.Px(840), Y: wm.Px(150), Width: wm.Px(380), Height: wm.Px(240)},
		Background:    colorViolet,
		BackgroundEnd: colorPink,
		FocusTag:      editor,
		Content: func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(unit.Dp(14)).Layout(gtx, material.Editor(d.th, editor, "").Layout)
		},
	})

	d.desk.Open(&winboxgio.Options{
		Options: wm.Options{
			Title: "Custom Color", Border: 4,
			X: wm.Px(700), Y: wm.Px(470), Width: wm.Px(450), Height: wm.Px(250),
		},
		Background: colorPink,
		Content:    swatches,
	})
}

func (d *demo) text(s string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(14)).Layout(gtx, material.Body1(d.th, s).Layout)
	}
}

// swatches draws into the body directly, with no widgets.
func swatches(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	cols := []color.NRGBA{
		{R: 0x00, G: 0x50, B: 0xff, A: 0xff}, {R: 0xff, G: 0x00, B: 0x5d, A: 0xff},
		{R: 0x00, G: 0xc8, B: 0x96, A: 0xff}, {R: 0xff, G: 0xb4, B: 0x00, A: 0xff},
		{R: 0x8e, G: 0x2d, B: 0xe2, A: 0xff},
	}
	r := gtx.Dp(28)
	for i, c := range cols {
		x := size.X*(i+1)/(len(cols)+1) - r
		y := size.Y/2 - r
		paint.FillShape(gtx.Ops, c, clip.Ellipse{Min: image.Pt(x, y), Max: image.Pt(x+2*r, y+2*r)}.Op(gtx.Ops))
	}
	return layout.Dimensions{Size: size}
}
