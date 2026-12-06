package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

// TestEveryColour checks each colour's look as the device checks it, as TestLook checks the shipped
// one: the same frames and pack, every frame within the device's limits, within the 12 MB budget.
func TestEveryColour(t *testing.T) {
	cyanPack, cyanPNGs, err := Shipped()
	if err != nil {
		t.Fatal(err)
	}
	for _, th := range Themes {
		pack, pngs, err := LookIn(th)
		if err != nil {
			t.Fatalf("%s: %v", th.Name, err)
		}
		if !slices.Equal(pack.Names(), cyanPack.Names()) {
			t.Errorf("%s names other frames than Cyan", th.Name)
		}
		used := 0
		for name, b := range pngs {
			if len(b) > addonapi.MaxImage {
				t.Errorf("%s: frame %s is %d bytes, over %d", th.Name, name, len(b), addonapi.MaxImage)
			}
			w, h, err := addonapi.TurnFrameDimensions(b)
			if err != nil {
				t.Fatalf("%s: frame %s: %v", th.Name, name, err)
			}
			used += w * h * 4
		}
		if used > addonapi.MaxTurnBudget {
			t.Errorf("%s: frames take %d bytes, over %d", th.Name, used, addonapi.MaxTurnBudget)
		}
		if err := addonapi.ValidTurnPack(&pack, func(n string) bool { _, ok := pngs[n]; return ok }); err != nil {
			t.Errorf("%s: %v", th.Name, err)
		}
		if th.Name != Cyan.Name && string(pngs["rings_00"]) == string(cyanPNGs["rings_00"]) {
			t.Errorf("%s draws the same rings as Cyan", th.Name)
		}
	}
}

// TestFailStandsApart: the failed frame must not be the colour of the rest of the look.
func TestFailStandsApart(t *testing.T) {
	for _, th := range Themes {
		if th.Fail == th.Accent {
			t.Errorf("%s fails in its own accent colour", th.Name)
		}
	}
	if Themes[0].Name != Cyan.Name {
		t.Error("Cyan, the default, must be offered first")
	}
}

// TestManifestOffersTheColours: the setting and the select offer exactly the colours drawn, and the
// manifest passes the device's own checks of settings and entities.
func TestManifestOffersTheColours(t *testing.T) {
	b, err := os.ReadFile("addon.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Capabilities []string          `json:"capabilities"`
		Settings     addonapi.Settings `json:"settings"`
		Entities     []addonapi.Entity `json:"entities"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{addonapi.CapTurnStyle, addonapi.CapSettings, addonapi.CapEntities} {
		if !slices.Contains(m.Capabilities, c) {
			t.Errorf("addon.json does not ask for %s", c)
		}
	}
	if err := m.Settings.Valid(); err != nil {
		t.Error(err)
	}
	if err := addonapi.ValidEntities(m.Entities); err != nil {
		t.Error(err)
	}
	f, ok := m.Settings.Field(settingColour)
	if !ok || f.Type != addonapi.TypeSelect || !slices.Equal(f.Options, ThemeNames()) {
		t.Errorf("the %q setting offers %q, the add-on draws %q", settingColour, f.Options, ThemeNames())
	}
	e, ok := addonapi.FindEntity(m.Entities, entityColour)
	if !ok || e.Domain != addonapi.DomainSelect || !slices.Equal(e.Options, ThemeNames()) {
		t.Errorf("the %q select offers %q, the add-on draws %q", entityColour, e.Options, ThemeNames())
	}
	for _, name := range ThemeNames() {
		if err := e.CheckState(name); err != nil {
			t.Errorf("the select refuses %s: %v", name, err)
		}
	}
}

// TestStartColour: the last choice wins on a restart, unless the setting was changed after it.
func TestStartColour(t *testing.T) {
	cases := []struct {
		setting  string
		kept     Chosen
		haveKept bool
		want     string
	}{
		{"", Chosen{}, false, "Cyan"},                                         // nothing set: the default
		{"Amber", Chosen{}, false, "Amber"},                                   // the setting
		{"amber", Chosen{}, false, "Amber"},                                   // any case
		{"Teal", Chosen{}, false, "Cyan"},                                     // not offered: the default
		{"Amber", Chosen{Colour: "Purple", Setting: "Amber"}, true, "Purple"}, // chosen in HA since
		{"Green", Chosen{Colour: "Purple", Setting: "Amber"}, true, "Green"},  // setting changed since
		{"Amber", Chosen{Colour: "Teal", Setting: "Amber"}, true, "Amber"},    // a kept colour no longer offered
	}
	for _, c := range cases {
		if got := StartColour(c.setting, c.kept, c.haveKept); got.Name != c.want {
			t.Errorf("setting %q, kept %+v: %s, want %s", c.setting, c.kept, got.Name, c.want)
		}
	}
}

// TestChosenIsKept: the choice survives a restart through the state folder.
func TestChosenIsKept(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if _, ok := loadChosen(); ok {
		t.Fatal("a choice before any was made")
	}
	want := Chosen{Colour: "Red", Setting: "Cyan"}
	saveChosen(want)
	got, ok := loadChosen()
	if !ok || got != want {
		t.Fatalf("kept %+v, %v; want %+v", got, ok, want)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), "colour.json.new")); !os.IsNotExist(err) {
		t.Error("the temporary file was left behind")
	}
}

// TestRecolourMatchesDrawing: a recoloured frame is the frame drawn in that colour, to within what the
// eye can't see (3 of 255 where it shows), and the same shape exactly (alpha). Amber, and Red, whose
// failed frame changes colour too.
func TestRecolourMatchesDrawing(t *testing.T) {
	for _, name := range []string{"Amber", "Red"} {
		th, _ := ThemeNamed(name)
		_, rec, err := LookIn(th)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range BuildIn(th).Frames {
			a, b := nrgba(t, PNG(f.Img)), nrgba(t, rec[f.Name])
			for i := 0; i < len(a.Pix); i += 4 {
				if a.Pix[i+3] != b.Pix[i+3] {
					t.Fatalf("%s %s: the shape differs at pixel %d", name, f.Name, i/4)
				}
				for c := range 3 {
					d := int(a.Pix[i+c]) - int(b.Pix[i+c])
					if d = abs(d) * int(a.Pix[i+3]) / 255; d > 3 {
						t.Fatalf("%s %s: pixel %d is %d off", name, f.Name, i/4, d)
					}
				}
			}
		}
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func nrgba(t *testing.T, b []byte) *image.NRGBA {
	t.Helper()
	src, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(src.Bounds())
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
	return img
}
