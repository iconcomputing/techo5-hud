package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
)

// previewBG is the navy the previews are drawn on, close to the Show's dark look.
var previewBG = color.RGBA{0x06, 0x10, 0x18, 0xff}

// WritePreview writes every frame as a PNG, and each phase as an animated GIF as the device plays it,
// with the voice level swelling and falling for the phases that follow the voice.
func WritePreview(dir string, l Look, t Theme) error {
	if err := os.MkdirAll(filepath.Join(dir, "frames"), 0o755); err != nil {
		return err
	}
	byName := map[string]*image.RGBA{}
	for _, f := range l.Frames {
		byName[f.Name] = f.Img
		if err := os.WriteFile(filepath.Join(dir, "frames", f.Name+".png"), PNG(f.Img), 0o644); err != nil {
			return err
		}
	}
	voice := []int{0, 1, 2, 3, 3, 2, 1, 2, 3, 1, 0, 0} // a level for each step of a loop
	for _, name := range []string{"listening", "thinking", "replying", "failed"} {
		pal := palette(t, name == "failed")
		ph := l.Pack.Phase(name)
		steps := max(len(ph.Frames), len(voice))
		if len(ph.Loud) == 0 {
			steps = len(ph.Frames)
		}
		anim := &gif.GIF{}
		for i := range steps {
			img := image.NewRGBA(image.Rect(0, 0, Size, Size))
			draw.Draw(img, img.Bounds(), image.NewUniform(previewBG), image.Point{}, draw.Src)
			draw.Draw(img, img.Bounds(), byName[ph.Frames[i%len(ph.Frames)]], image.Point{}, draw.Over)
			if len(ph.Loud) > 0 {
				draw.Draw(img, img.Bounds(), byName[ph.Loud[voice[i%len(voice)]*(len(ph.Loud)-1)/3]], image.Point{}, draw.Over)
			}
			p := image.NewPaletted(img.Bounds(), pal)
			draw.FloydSteinberg.Draw(p, p.Bounds(), img, image.Point{})
			anim.Image = append(anim.Image, p)
			anim.Delay = append(anim.Delay, 100/ph.FPS)
		}
		f, err := os.Create(filepath.Join(dir, name+".gif"))
		if err != nil {
			return err
		}
		err = gif.EncodeAll(f, anim)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return fmt.Errorf("%s.gif: %w", name, err)
		}
	}
	return nil
}

// palette runs from the navy through the theme's accent to its core, or to its fail colour for the
// failed frame only, so the glows keep their smooth falloff in a GIF.
func palette(t Theme, failed bool) color.Palette {
	var p color.Palette
	mix := func(a, b color.RGBA, n int) {
		for i := range n {
			k := float64(i) / float64(n-1)
			p = append(p, color.RGBA{
				uint8(float64(a.R) + (float64(b.R)-float64(a.R))*k),
				uint8(float64(a.G) + (float64(b.G)-float64(a.G))*k),
				uint8(float64(a.B) + (float64(b.B)-float64(a.B))*k), 0xff})
		}
	}
	rgb := func(c color.NRGBA) color.RGBA { return color.RGBA{c.R, c.G, c.B, 0xff} }
	if failed {
		mix(previewBG, rgb(t.Fail), 200)
		return p
	}
	mix(previewBG, rgb(t.Accent), 200)
	mix(rgb(t.Accent), rgb(t.Core), 56)
	return p
}

// WriteColours writes one picture of the look in every colour, side by side, as the listening screen
// shows it with a voice at middle loudness, from the frames the device is sent.
func WriteColours(path string) error {
	sheet := image.NewRGBA(image.Rect(0, 0, Size*len(Themes), Size))
	draw.Draw(sheet, sheet.Bounds(), image.NewUniform(previewBG), image.Point{}, draw.Src)
	for i, t := range Themes {
		_, pngs, err := LookIn(t)
		if err != nil {
			return err
		}
		at := image.Pt(i*Size, 0)
		for _, name := range []string{"rings_03", "hear_2"} {
			img, err := png.Decode(bytes.NewReader(pngs[name]))
			if err != nil {
				return err
			}
			draw.Draw(sheet, image.Rectangle{at, at.Add(image.Pt(Size, Size))}, img, image.Point{}, draw.Over)
		}
	}
	return os.WriteFile(path, PNG(sheet), 0o644)
}
