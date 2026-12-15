#!/system/bin/sh
MODDIR=${0%/*}
BIN="$MODDIR/bin/shiroctl"
while [ "$(getprop sys.boot_completed)" != 1 ]; do sleep 5; done
sleep 10
for attempt in 1 2 3; do
 [ -f "$MODDIR/disable" ] && exit 0
 [ -f "$MODDIR/remove" ] && exit 0
 "$BIN" daemon && exit 0
 "$BIN" recover || exit 1
 sleep 10
done
"$BIN" pause
