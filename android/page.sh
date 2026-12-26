#!/bin/bash
# Prints index.html as the Android app needs it: page.sh [updates]. Licence: GPL-3.0-or-later
u=""; [ "${1:-}" = updates ] && u="window.STUYOU_UPDATES=true;"
sed "s#<head>#<head><script>window.STUYOU_ANDROID=true;$u</script>#; s/this computer/this phone/g; s/your other computers/your other devices/g" "$(dirname "$0")/../index.html"
