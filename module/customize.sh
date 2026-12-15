#!/system/bin/sh
[ "$(getprop ro.product.cpu.abi)" = arm64-v8a ] || abort "需要 ARM64"
[ "$(getprop ro.build.version.sdk)" -ge 33 ] || abort "需要 Android 13 或更高版本"
set_perm_recursive "$MODPATH" 0 0 0755 0644
set_perm "$MODPATH/bin/shiroctl" 0 0 0755
for f in service action uninstall; do set_perm "$MODPATH/$f.sh" 0 0 0755; done
ui_print "Shiro Scheduler · 重启后生效"
