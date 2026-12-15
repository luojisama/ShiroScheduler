#!/system/bin/sh
BIN="${0%/*}/bin/shiroctl"
"$BIN" pause
sleep 4
if "$BIN" recover; then
 rm -rf /data/adb/shiro_scheduler
fi
