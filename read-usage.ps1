param([string]$Serial="")
$ErrorActionPreference="Stop"
$device=@()
if($Serial){$device=@("-s",$Serial)}
$raw=adb @device shell "su -c '/data/adb/modules/shiro_scheduler/bin/shiroctl stats'"
if($LASTEXITCODE -ne 0){throw "Connect phone via ADB and verify Root."}
$usage=$raw | ConvertFrom-Json -AsHashtable
foreach($day in ($usage.Keys | Sort-Object)){
 foreach($package in $usage[$day].Keys){
  foreach($mode in $usage[$day][$package].Keys){
   $v=$usage[$day][$package][$mode]
   $power=if($v.MeterSeconds -ge 60 -and $v.MWh -gt 0){[math]::Round(3.6*$v.MWh/$v.MeterSeconds,3)}
   [pscustomobject]@{Date=$day;App=$package;Mode=$mode;Seconds=$v.Seconds;DischargeSeconds=$v.MeterSeconds;MWh=$v.MWh;AvgW=$power;HzSeconds=($v.HzSeconds|ConvertTo-Json -Compress)}
  }
 }
}
