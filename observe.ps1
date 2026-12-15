param([string]$Serial="",[int]$Minutes=10,[int]$Interval=15)
$ErrorActionPreference="Stop"
$device=@()
if($Serial){$device=@("-s",$Serial)}
[void](New-Item -ItemType Directory -Force -Path (Join-Path $PSScriptRoot "dist"))
$end=(Get-Date).AddMinutes($Minutes)
$out=Join-Path $PSScriptRoot ("dist/session-"+(Get-Date -Format yyyyMMdd-HHmmss)+".csv")
while ((Get-Date) -lt $end) {
    $line=adb @device shell "su -c '/data/adb/modules/shiro_scheduler/bin/shiroctl status'"
    if ($LASTEXITCODE -ne 0) { throw "ADB disconnected" }
    $r=$line | ConvertFrom-Json
    if (-not $r.online) { throw "Scheduler offline" }
    $s=$r.state
    $s | Select-Object Time,Status,Scene,Mode,Percent,Temp,Watts,Average,Target,Busy,GPU,Level,Applied,Hours | Export-Csv -NoTypeInformation -Append -Path $out
    Write-Output "$($s.Time) $($s.Status) $($s.Scene) $($s.Watts)W avg=$($s.Average) level=$($s.Level) nodes=$($s.Applied)"
    Start-Sleep -Seconds ([math]::Max(5,$Interval))
}
