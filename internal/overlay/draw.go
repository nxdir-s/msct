package overlay

import (
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/overlay/kit"
)

// painter draws scenes. It keeps the capture picture and the picture round
// the mesos box as textures, each made again only when the engine
// publishes another.
type painter struct {
	canvas *kit.Canvas

	capture textured
	mesos   textured
}

// textured is one capture picture as a texture.
type textured struct {
	picture *ebiten.Image
	// of is the pixels the texture was made from.
	of *valobj.Frame
}

func newPainter(fonts *kit.Fonts, theme kit.Theme) *painter {
	return &painter{canvas: kit.NewCanvas(fonts, theme)}
}

// texture is the capture as a texture. The pixels of a published capture
// are never written to again, so the same Frame is the same picture.
func (p *textured) texture(view *valobj.CaptureView) *ebiten.Image {
	if view.Image == p.of && p.picture != nil {
		return p.picture
	}

	if p.picture != nil {
		p.picture.Deallocate()
		p.picture = nil
	}

	p.of = view.Image

	frame := view.Image
	if frame == nil || frame.Width <= 0 || frame.Height <= 0 {
		return nil
	}

	// A Frame is BGRA with a stride; a texture takes RGBA, row on row.
	rgba := make([]byte, frame.Width*frame.Height*4)

	for y := range frame.Height {
		row := frame.Pix[y*frame.Stride:]
		out := rgba[y*frame.Width*4:]

		for x := range frame.Width {
			out[x*4], out[x*4+1], out[x*4+2], out[x*4+3] = row[x*4+2], row[x*4+1], row[x*4], 0xff
		}
	}

	p.picture = ebiten.NewImage(frame.Width, frame.Height)
	p.picture.WritePixels(rgba)

	return p.picture
}

// paint draws scene on dst, which has scale pixels per point: the panels
// first, then what sits on them. The window has no ground of its own: what
// no panel covers stays see-through, so the docked card shows the game
// round its corners and beside its tab.
func (p *painter) paint(dst *ebiten.Image, scale float64, scene *Scene) {
	c := p.canvas
	c.Target(dst, scale)

	for i := range scene.Panels {
		c.Panel(scene.Panels[i])
	}

	for i := range scene.Lines {
		c.Line(scene.Lines[i])
	}

	for i := range scene.Bars {
		c.Progress(scene.Bars[i])
	}

	for i := range scene.Dots {
		c.Dot(scene.Dots[i])
	}

	for i := range scene.Labels {
		c.Label(scene.Labels[i])
	}

	for i := range scene.Pills {
		c.Pill(scene.Pills[i])
	}

	for i := range scene.Buttons {
		c.Button(scene.Buttons[i])
	}

	for i := range scene.Toggles {
		c.Toggle(scene.Toggles[i])
	}

	for i := range scene.Fields {
		c.TextField(&scene.Fields[i])
	}

	for i := range scene.Lists {
		c.List(&scene.Lists[i])
	}

	p.picture(scene.Picture, &p.capture)
	p.picture(scene.Mesos, &p.mesos)
}

// picture draws one capture picture with its boxes and its selection.
func (p *painter) picture(pic *Picture, kept *textured) {
	if pic == nil {
		return
	}

	c := p.canvas
	theme := c.Theme()

	c.Fill(pic.Rect.Inset(-1), 0, theme.Line)

	if texture := kept.texture(pic.View); texture != nil {
		c.Image(texture, pic.Rect)
	}

	for i := range pic.Boxes {
		clr := theme.BoxExp

		switch pic.Boxes[i].Kind {
		case "pct":
			clr = theme.BoxPct
		case "mesos":
			clr = theme.BoxMesos
		}

		c.Box(pic.Boxes[i].Rect, 1, clr)
	}

	if !pic.Selection.Empty() {
		c.Fill(pic.Selection, 0, kit.Alpha(theme.Select, 0.18))
		c.Box(pic.Selection, 2, theme.Select)
	}
}
