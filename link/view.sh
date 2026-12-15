#!/bin/sh
set -eu
cd /mnt/us/extensions/folio
read -r target <address
exec ./display view "$target"
