#!/bin/sh
# Name: Folio
# Author: Folio
app=/mnt/us/extensions/folio
if command -v setsid >/dev/null 2>&1; then
    setsid /bin/sh "$app/launch.sh" </dev/null >"$app/launch.log" 2>&1 &
else
    nohup /bin/sh "$app/launch.sh" </dev/null >"$app/launch.log" 2>&1 &
fi
