#!/bin/sh
# Copies the parts shared with the Thistle browser from a checkout of it: the Patch chat, moods, RBIScript and the feed reader.
# They stay unchanged here, so people in Thistle and Thistle Mail always speak the same language.
#   tools/from-thistle.sh ../Thistle
set -e
from="${1:?say where Thistle is}/extension"; to="$(dirname "$0")/../web/thistle"
for f in shared/parser.js shared/interp.js shared/qr.js shared/ui.css patch/account.js patch/code.js patch/net.js patch/patch.css patch/patch.html patch/patch.js patch/relay.js patch/together.js patch/weatherbot.js feeds/parse.js mood/draw.js mood/sound.js mood/mood.js mood/mood-page.js mood/mood.css mood/mood.html mood/starters/rainy-tower.rbis mood/starters/harbour.rbis mood/starters/glen.rbis mood/starters/neon.rbis mood/starters/study.rbis; do
  mkdir -p "$to/$(dirname "$f")"; cp "$from/$f" "$to/$f"
done
