package main

import (
	"testing"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

// TestLook checks the look as the device checks it: every frame's bytes and size, the pack, and the
// frames' memory budget and count.
func TestLook(t *testing.T) {
	pack, pngs, err := Shipped()
	if err != nil {
		t.Fatal(err)
	}
	has := map[string]bool{}
	used := 0
	for name, b := range pngs {
		has[name] = true
		if len(b) > addonapi.MaxImage {
			t.Errorf("frame %s is %d bytes, over %d", name, len(b), addonapi.MaxImage)
		}
		w, h, err := addonapi.TurnFrameDimensions(b)
		if err != nil {
			t.Fatalf("frame %s: %v", name, err)
		}
		used += w * h * 4
	}
	if len(has) > addonapi.MaxTurnFrames {
		t.Errorf("%d frames, over %d", len(has), addonapi.MaxTurnFrames)
	}
	if used > addonapi.MaxTurnBudget {
		t.Errorf("frames take %d bytes, over the %d budget", used, addonapi.MaxTurnBudget)
	}
	if err := addonapi.ValidTurnPack(&pack, func(n string) bool { return has[n] }); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d frames, %d of %d bytes", len(pngs), used, addonapi.MaxTurnBudget)
}

// TestShippedIsCurrent fails when the drawing code has changed but go generate was not run again.
func TestShippedIsCurrent(t *testing.T) {
	_, pngs, err := Shipped()
	if err != nil {
		t.Fatal(err)
	}
	l := Build()
	if len(l.Frames) != len(pngs) {
		t.Fatalf("%d frames drawn, %d shipped: run go generate", len(l.Frames), len(pngs))
	}
	for _, f := range l.Frames {
		if string(PNG(f.Img)) != string(pngs[f.Name]) {
			t.Fatalf("frame %s differs from the shipped one: run go generate", f.Name)
		}
	}
}
