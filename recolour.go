package main

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/png"
)

// Recolour makes a shipped Cyan frame into the same frame in another theme, in a fraction of the time
// drawing it again takes on a Show. Every Cyan frame is drawn in only two colours, the accent and the
// core, laid over each other at different strengths (the failed frame in only the fail colour), so
// every pixel is a mix along the line from one to the other: Recolour finds how far along it is and
// puts it at the same place on the new theme's line, its alpha kept.
func Recolour(b []byte, failed bool, t Theme) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	img := image.NewNRGBA(src.Bounds())
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)

	from0, from1 := Cyan.Accent, Cyan.Core
	to0, to1 := t.Accent, t.Core
	if failed {
		if t.Fail == Cyan.Fail {
			return b, nil
		}
		from0, from1, to0, to1 = Cyan.Fail, Cyan.Fail, t.Fail, t.Fail
	}
	span := [3]float64{float64(from1.R) - float64(from0.R), float64(from1.G) - float64(from0.G), float64(from1.B) - float64(from0.B)}
	den := span[0]*span[0] + span[1]*span[1] + span[2]*span[2]
	p := img.Pix
	for i := 0; i < len(p); i += 4 {
		if p[i+3] == 0 {
			continue
		}
		k := 0.0
		if den > 0 { // the pixel's place on the line from0..from1, 0 to 1
			k = ((float64(p[i])-float64(from0.R))*span[0] + (float64(p[i+1])-float64(from0.G))*span[1] +
				(float64(p[i+2])-float64(from0.B))*span[2]) / den
			k = min(max(k, 0), 1)
		}
		p[i] = mixByte(to0.R, to1.R, k)
		p[i+1] = mixByte(to0.G, to1.G, k)
		p[i+2] = mixByte(to0.B, to1.B, k)
	}
	var out bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&out, img); err != nil {
		return nil, fmt.Errorf("encoding: %w", err)
	}
	return out.Bytes(), nil
}

func mixByte(a, b uint8, k float64) uint8 {
	return uint8(float64(a) + (float64(b)-float64(a))*k + 0.5)
}
