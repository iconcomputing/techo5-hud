# techo5-hud

A holographic HUD look for [TECHO5](https://github.com/HuskerMinion/techo5)'s voice screen: cyan rings
that turn while the device listens, a scanning arc while Home Assistant thinks, and a glowing core that
swells with the voice while it answers. Under them, the phase's name (LISTENING, PROCESSING, RESPONSE)
in spaced capitals over a fading line.

| Listening | Thinking | Answering |
| --- | --- | --- |
| ![Listening](docs/listening.gif) | ![Thinking](docs/thinking.gif) | ![Answering](docs/replying.gif) |

The previews simulate a voice; on the device the bars and the core follow the real one.

## Using it

Install **techo5-hud** from the **Add-ons** card on your TECHO5 device's setup page (**System** tab),
then pick it on the **Turn screen** setting, on the device (swipe down → Device) or in Home Assistant.
The pictures sit to the left of the turn's words, as the Face does, in your screen's own theme, font and
night dimming.

It runs on the Echo Show family and the Echo Spot. On a Dot there is no screen to draw it on.

## What it does on the device

It uses one capability of TECHO5's [add-on API](https://github.com/HuskerMinion/techo5/blob/main/docs/addon-api.md),
`turn.style`. When it starts it connects to the device's add-on socket, puts its 35 frames (PNG,
288 × 288, 11.6 MB of the 12 MB the device allows) and the pack naming them, then waits, reading and
ignoring what the device sends. It connects again, with backoff, if the device restarts.

- **Hears and sees nothing.** `turn.style` never sees what is said; the device draws the turns itself.
- **No network.** It opens no ports and connects to nothing but the device's own add-on socket.
- **Writes nothing.** No files, no state folder use, no cache; it logs a line or two to stderr, which TECHO5 keeps in its log.
- **Downloads nothing.** The frames are drawn when the program is built and shipped inside it.

## Building

Needs Go 1.27 or later.

```sh
go generate ./...   # draw the look into look/ (only after changing frames.go)
go test ./...       # check every frame and the pack as a device does
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags "-s -w" -o techo5-hud-arm .
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o techo5-hud-arm64 .
go run . -preview preview   # animated GIFs of each phase in preview/
```

On Windows, `build.ps1` does all of it.

On Linux, `scripts/fake-device-check.sh` runs the add-on against TECHO5's own fake device, built from
the TECHO5 commit `go.mod` pins. It checks that the device takes the look and draws each phase as a
Show 5 does into `fake-device/`. CI runs it on every push and keeps the pictures as an artifact.

`frames.go` draws everything with [golang.org/x/image/vector](https://pkg.go.dev/golang.org/x/image/vector)
from measurements in a 480 × 480 design box. Each ring turns by whole repeats of its dash pattern over
its loop, so the loops have no jump. Listening and answering share the turning rings; the voice bars
and the answering core are TECHO5's "loud" frames, drawn over them by how loud the voice is.

## Releases

Pushing a tag `vX.Y.Z` that matches `addon.json`'s version runs the release workflow. It checks that
the shipped look is the one the code draws, runs the tests, and builds the static `linux/arm` and `linux/arm64` binaries.
It then publishes `techo5-hud-arm`, `techo5-hud-arm64`, `addon.json` and `SHA256SUMS` with a build provenance attestation.

## Licence

MIT. Uses TECHO5's add-on client (`echod/pkg/addonapi`, MIT) and `golang.org/x/image` (BSD).
