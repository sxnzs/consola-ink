#!/bin/sh
set -eu
cd /mnt/us/extensions/consola
read -r target <address
if [ -f burst ]; then
    exec ./display view "$target" --burst
fi
exec ./display view "$target"
