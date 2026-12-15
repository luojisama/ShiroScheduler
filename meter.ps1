param([string]$Serial="")
$ErrorActionPreference="Stop"
$device=@()
if($Serial){$device=@("-s",$Serial)}
[void](New-Item -ItemType Directory -Force -Path (Join-Path $PSScriptRoot "dist"))
function Read-BatterySample {
    $r=adb @device shell "su -c 'date +%s; cd /sys/class/power_supply/battery && cat status charge_counter voltage_now; cat /data/adb/shiro_scheduler/state'"
    if ($LASTEXITCODE -ne 0 -or $r[1].Trim() -ne "Discharging") { throw "No discharge data" }
    $state=$r[4] | ConvertFrom-Json
    [pscustomobject]@{Time=[long]$r[0];Charge=[double]$r[2];Voltage=[double]$r[3];Average=$state.Average;Status=$state.Status;Applied=$state.Applied}
}
$start=Read-BatterySample
$previous=$start
$total=0.0
$out=Join-Path $PSScriptRoot ("dist/meter-"+(Get-Date -Format yyyyMMdd-HHmmss)+".csv")
$start | Export-Csv -Path $out -NoTypeInformation
do {
    Start-Sleep -Seconds 10
    $sample=Read-BatterySample
    $sample | Export-Csv -Path $out -NoTypeInformation -Append
    $total+=($previous.Charge-$sample.Charge)*($previous.Voltage+$sample.Voltage)/2e12
    $previous=$sample
    $seconds=$sample.Time-$start.Time
    Write-Output "$seconds s mean=$([math]::Round(3600*$total/$seconds,3)) W scheduler=$($sample.Average) W $($sample.Status) nodes=$($sample.Applied)"
} while ($seconds -lt 300)
