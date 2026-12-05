// techo5-hud gives a TECHO5 device a holographic HUD look for its voice turns: rings that turn while it
// listens, a scanning arc while Home Assistant thinks, and a core that swells with the voice while it
// answers. It puts the pictures and the pack after connecting and then waits; the device draws the turns
// itself, and the add-on never hears or sees what is said.
//
// The look comes in a few colours. The owner picks one with the Colour setting on the setup page or
// with the "HUD colour" select in Home Assistant; either redraws the frames in that colour and puts them
// again, and the choice is kept in the add-on's state folder for the next start.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

// The setting's key and the select's id, in addon.json.
const (
	settingColour = "colour"
	entityColour  = "colour"
)

func main() {
	gen := flag.String("gen", "", "draw the look into this folder (the build does this: go generate), then exit")
	preview := flag.String("preview", "", "write animated previews of each phase to this folder, then exit")
	colour := flag.String("colour", "Cyan", "with -preview: the colour to draw, or all for a folder of each")
	flag.Parse()

	switch {
	case *gen != "":
		exitOn(Generate(*gen))
		return
	case *preview != "":
		exitOn(writePreviews(*preview, *colour))
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	wait := time.Second
	for ctx.Err() == nil {
		started := time.Now()
		err := serve(ctx)
		if ctx.Err() != nil {
			return
		}
		if time.Since(started) > time.Minute {
			wait = time.Second
		}
		slog.Warn("connection to the device ended; trying again", "err", err, "in", wait)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(wait*2, 30*time.Second)
	}
}

func exitOn(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func writePreviews(dir, colour string) error {
	if colour == "all" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if err := WriteColours(filepath.Join(dir, "colours.png")); err != nil {
			return err
		}
		for _, t := range Themes {
			if err := WritePreview(filepath.Join(dir, t.Name), BuildIn(t), t); err != nil {
				return err
			}
		}
		return nil
	}
	t, ok := ThemeNamed(colour)
	if !ok {
		return fmt.Errorf("no colour %q: one of %v, or all", colour, ThemeNames())
	}
	return WritePreview(dir, BuildIn(t), t)
}

// Chosen is the colour last chosen, kept in the state folder, and the Colour setting as it was then: a
// setting saved since (while the add-on was not running to hear it) wins over a choice made before it.
type Chosen struct {
	Colour  string `json:"colour"`
	Setting string `json:"setting"`
}

// chosenPath is where the choice is kept: the add-on's state folder, its home on the device.
func chosenPath() string {
	home := os.Getenv("HOME")
	if home == "" {
		return ""
	}
	return filepath.Join(home, "colour.json")
}

func loadChosen() (Chosen, bool) {
	var c Chosen
	p := chosenPath()
	if p == "" {
		return c, false
	}
	b, err := os.ReadFile(p)
	if err != nil || json.Unmarshal(b, &c) != nil {
		return c, false
	}
	return c, true
}

// saveChosen keeps the choice, written whole or not at all. It writes only when the colour changes.
func saveChosen(c Chosen) {
	p := chosenPath()
	if p == "" {
		return
	}
	b, _ := json.Marshal(c)
	tmp := p + ".new"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		slog.Warn("keeping the colour", "err", err)
		return
	}
	if err := os.Rename(tmp, p); err != nil {
		slog.Warn("keeping the colour", "err", err)
	}
}

// StartColour is the colour to draw on connecting: the one chosen last, unless the Colour setting has
// changed since it was chosen, in which case the setting.
func StartColour(setting string, kept Chosen, haveKept bool) Theme {
	settingTheme, ok := ThemeNamed(setting)
	if !ok {
		settingTheme = Cyan
	}
	if haveKept && kept.Setting == settingTheme.Name {
		if t, ok := ThemeNamed(kept.Colour); ok {
			return t
		}
	}
	return settingTheme
}

// session is one connection to the device.
type session struct {
	cl      *addonapi.Client
	theme   Theme  // the colour on the device now
	setting string // the Colour setting as last heard
}

// serve connects, puts the look in the chosen colour, and then follows the setting and the select until
// the connection ends.
func serve(ctx context.Context) error {
	dctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	cl, err := addonapi.Dial(dctx, "")
	cancel()
	if err != nil {
		return err
	}
	defer cl.Close()
	slog.Info("connected", "device", cl.Welcome().Device)

	s := &session{cl: cl, setting: Cyan.Name}
	if v, err := cl.Settings(ctx); err != nil {
		slog.Warn("reading the settings; using Cyan", "err", err)
	} else if name, _ := v[settingColour].(string); name != "" {
		s.setting = name
	}
	kept, haveKept := loadChosen()
	t := StartColour(s.setting, kept, haveKept)
	if err := s.put(ctx, t); err != nil {
		return err
	}
	if want := (Chosen{Colour: t.Name, Setting: settingName(s.setting)}); !haveKept || kept != want {
		saveChosen(want)
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case ev, ok := <-cl.Events():
			if !ok {
				if err := cl.Err(); err != nil {
					return err
				}
				return errors.New("the device closed the connection")
			}
			if err := s.event(ctx, ev); err != nil {
				return err
			}
		}
	}
}

// settingName is the setting's colour by its theme's name, Cyan for none or one not offered.
func settingName(setting string) string {
	if t, ok := ThemeNamed(setting); ok {
		return t.Name
	}
	return Cyan.Name
}

// event answers what the device sends: a new Colour setting, or Home Assistant's select set. Anything
// else is read and let go, so the device's queue for the add-on never fills.
func (s *session) event(ctx context.Context, ev addonapi.Event) error {
	switch ev.Event {
	case addonapi.EventSettings:
		var v addonapi.Values
		if json.Unmarshal(ev.Data, &v) != nil {
			return nil
		}
		name, _ := v.Values[settingColour].(string)
		s.setting = settingName(name)
		t, _ := ThemeNamed(s.setting)
		slog.Info("colour from the setup page", "colour", t.Name)
		return s.choose(ctx, t)
	case addonapi.EventEntityCommand:
		var c addonapi.EntityCommand
		if json.Unmarshal(ev.Data, &c) != nil || c.ID != entityColour {
			return nil
		}
		name, _ := c.State.(string)
		t, ok := ThemeNamed(name)
		if !ok {
			// Not a colour we offer: say again which one is on, so the select shows the truth.
			return s.cl.SetEntity(ctx, entityColour, s.theme.Name)
		}
		slog.Info("colour from Home Assistant", "colour", t.Name)
		return s.choose(ctx, t)
	}
	return nil
}

// choose puts the look in a new colour, keeps the choice, and says it to Home Assistant.
func (s *session) choose(ctx context.Context, t Theme) error {
	if t.Name == s.theme.Name {
		return s.cl.SetEntity(ctx, entityColour, t.Name)
	}
	if err := s.put(ctx, t); err != nil {
		return err
	}
	saveChosen(Chosen{Colour: t.Name, Setting: settingName(s.setting)})
	return nil
}

// put draws the look in a colour, puts every frame (a frame of a name already put is replaced) and the
// pack, and sets the select to the colour.
func (s *session) put(ctx context.Context, t Theme) error {
	started := time.Now()
	pack, pngs, err := LookIn(t)
	if err != nil {
		return err
	}
	drawn := time.Since(started)

	// About ten frames a second: the device takes at most 20 requests a second.
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	var used int
	for _, name := range pack.Names() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.cl.Done():
			return s.cl.Err()
		case <-tick.C:
		}
		b, err := s.cl.PutTurnFrame(ctx, name, pngs[name])
		if err != nil {
			return fmt.Errorf("frame %s: %w", name, err)
		}
		used = b.Used
	}
	if err := s.cl.SetTurnPack(ctx, pack); err != nil {
		return fmt.Errorf("pack: %w", err)
	}
	s.theme = t
	slog.Info("HUD look ready", "colour", t.Name, "frames", len(pack.Names()), "bytes", used,
		"drawn_in", drawn.Round(time.Millisecond))
	return s.cl.SetEntity(ctx, entityColour, t.Name)
}
