#!/bin/sh
set -eu
cd /mnt/us/extensions/consola
read -r target <address
exec ./display view "$target"
