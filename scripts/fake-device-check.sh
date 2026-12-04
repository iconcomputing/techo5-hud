#!/usr/bin/env bash
# Runs techo5-hud against TECHO5's own fake device (echod/cmd/techo5-addon-fake), built from the same
# TECHO5 commit go.mod pins, so the add-on talks to the device's real server code. It checks the pack is
# accepted and every frame decodes, and leaves each phase drawn as a Show 5 draws it in fake-device/.
set -euo pipefail
cd "$(dirname "$0")/.."

ver="$(go list -m -f '{{.Version}}' github.com/HuskerMinion/techo5/echod)"
commit="${ver##*-}"
echo "TECHO5 commit from go.mod: $commit"

work="$(mktemp -d)"
git clone --quiet --filter=blob:none https://github.com/HuskerMinion/techo5 "$work/techo5"
git -C "$work/techo5" checkout --quiet "$commit"
(cd "$work/techo5/echod" && go build -o "$work/fake" ./cmd/techo5-addon-fake)

go build -o "$work/techo5-hud" .
rm -rf fake-device && mkdir fake-device

# 35 frames at ten a second take about 4 seconds; give it 15, then stop the fake.
(sleep 15; echo quit) | "$work/fake" -manifest addon.json -png fake-device/hud.png -size show5 -- "$work/techo5-hud" \
  | tee fake-device/fake.log

grep -q "the turn look is set" fake-device/fake.log || { echo "FAIL: the fake device never took the look"; exit 1; }
if grep -Eq "would draw Classic|could not be drawn|does not decode" fake-device/fake.log; then
  echo "FAIL: the fake device refused part of the look"; exit 1
fi
ls fake-device/hud-turn-*.png >/dev/null || { echo "FAIL: no phases drawn"; exit 1; }
echo "OK: the look was accepted, and each phase is drawn in fake-device/"
