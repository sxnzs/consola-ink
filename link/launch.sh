#!/bin/sh
set -eu
app=/mnt/us/extensions/consola
term=/mnt/us/extensions/kterm
cd "$term"
for binary in "$term/bin/kterm" "$app/display"; do
    [ -x "$binary" ] || chmod +x "$binary"
done
export DISPLAY="${DISPLAY:-:0}" TERM=xterm TERMINFO="$term/vte/terminfo"
exec "$term/bin/kterm" -l "$term/layouts/keyboard-300dpi.xml" \
    -o R -k 0 -c 0 -s 6 -t UTF-8 -e "/bin/sh $app/view.sh"
