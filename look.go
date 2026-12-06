package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

// The look is drawn once on the build machine (go run . -gen look) and shipped inside the program,
// so the device puts it the moment it connects instead of drawing for a minute first.
//
//go:generate go run . -gen look

//go:embed look/*.png look/pack.json
var shipped embed.FS

// Generate draws the look into dir: a PNG for each frame and the pack as pack.json.
func Generate(dir string) error {
	l := Build()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	old, _ := filepath.Glob(filepath.Join(dir, "*.png"))
	for _, f := range old {
		os.Remove(f)
	}
	for _, f := range l.Frames {
		if err := os.WriteFile(filepath.Join(dir, f.Name+".png"), PNG(f.Img), 0o644); err != nil {
			return err
		}
	}
	b, err := json.MarshalIndent(l.Pack, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "pack.json"), append(b, '\n'), 0o644)
}

// Shipped is the look built into the program: the pack and every frame it names, as PNG.
func Shipped() (addonapi.TurnPack, map[string][]byte, error) {
	var pack addonapi.TurnPack
	b, err := shipped.ReadFile("look/pack.json")
	if err != nil {
		return pack, nil, err
	}
	if err := json.Unmarshal(b, &pack); err != nil {
		return pack, nil, fmt.Errorf("pack.json: %w", err)
	}
	pngs := map[string][]byte{}
	for _, n := range pack.Names() {
		if pngs[n], err = shipped.ReadFile("look/" + n + ".png"); err != nil {
			return pack, nil, err
		}
	}
	return pack, pngs, nil
}

// LookIn is the look in a theme's colours, as the device takes it: Cyan is the one shipped, and any
// other is the shipped frames recoloured (Recolour), which takes a moment where drawing takes a minute.
func LookIn(t Theme) (addonapi.TurnPack, map[string][]byte, error) {
	pack, pngs, err := Shipped()
	if err != nil || t.Name == Cyan.Name {
		return pack, pngs, err
	}
	failed := map[string]bool{}
	for _, n := range pack.Phase(addonapi.TurnFailed).Frames {
		failed[n] = true
	}
	out := make(map[string][]byte, len(pngs))
	for n, b := range pngs {
		if out[n], err = Recolour(b, failed[n], t); err != nil {
			return pack, nil, fmt.Errorf("frame %s: %w", n, err)
		}
	}
	return pack, out, nil
}
