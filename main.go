// techo5-hud gives a TECHO5 device a holographic HUD look for its voice turns: cyan rings that turn
// while it listens, a scanning arc while Home Assistant thinks, and a core that swells with the voice
// while it answers. It puts the pictures and the pack once after connecting and then only waits; the
// device draws the turns itself, and the add-on never hears or sees what is said.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

func main() {
	gen := flag.String("gen", "", "draw the look into this folder (the build does this: go generate), then exit")
	preview := flag.String("preview", "", "write animated previews of each phase to this folder, then exit")
	flag.Parse()

	switch {
	case *gen != "":
		exitOn(Generate(*gen))
		return
	case *preview != "":
		exitOn(WritePreview(*preview, Build()))
		return
	}

	pack, pngs, err := Shipped()
	exitOn(err)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	wait := time.Second
	for ctx.Err() == nil {
		started := time.Now()
		err := serve(ctx, pack, pngs)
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

// serve connects, puts every frame and the pack, and waits until the connection ends.
func serve(ctx context.Context, pack addonapi.TurnPack, pngs map[string][]byte) error {
	dctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	cl, err := addonapi.Dial(dctx, "")
	cancel()
	if err != nil {
		return err
	}
	defer cl.Close()
	slog.Info("connected", "device", cl.Welcome().Device)

	// About ten frames a second: the device takes at most 20 requests a second.
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	var used int
	for _, name := range pack.Names() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-cl.Done():
			return cl.Err()
		case <-tick.C:
		}
		b, err := cl.PutTurnFrame(ctx, name, pngs[name])
		if err != nil {
			return fmt.Errorf("frame %s: %w", name, err)
		}
		used = b.Used
	}
	if err := cl.SetTurnPack(ctx, pack); err != nil {
		return fmt.Errorf("pack: %w", err)
	}
	slog.Info("HUD look ready", "frames", len(pack.Names()), "bytes", used)

	// Nothing more to do: read (and ignore) what the device sends, so its queue for us never fills.
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case _, ok := <-cl.Events():
			if !ok {
				if err := cl.Err(); err != nil {
					return err
				}
				return errors.New("the device closed the connection")
			}
		}
	}
}
