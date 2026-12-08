# Copyright (c) 2026 jrand0m. All rights reserved.
# Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
# Copying this code or making clean-room copies of this product is forbidden.

# Run lootarr at logon as the current user, restarted on failure, with no admin rights.
# (With admin rights prefer the Windows service: lootarr service install.)
#   powershell -ExecutionPolicy Bypass -File lootarr-task.ps1
# Remove: Unregister-ScheduledTask -TaskName lootarr -Confirm:$false
$ErrorActionPreference = 'Stop'

$exe = (Get-Command lootarr -ErrorAction Stop).Source
$data = Join-Path $env:LOCALAPPDATA 'lootarr'
New-Item -ItemType Directory -Force -Path $data | Out-Null

$action = New-ScheduledTaskAction -Execute $exe -Argument "--data.dir=`"$data`"" -WorkingDirectory $data
$trigger = New-ScheduledTaskTrigger -AtLogOn -User $env:USERNAME
$settings = New-ScheduledTaskSettingsSet -RestartCount 3 -RestartInterval (New-TimeSpan -Minutes 1) `
  -ExecutionTimeLimit ([TimeSpan]::Zero) -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
Register-ScheduledTask -TaskName 'lootarr' -Action $action -Trigger $trigger -Settings $settings `
  -Description 'lootarr media automation server' -Force | Out-Null
Start-ScheduledTask -TaskName 'lootarr'
Write-Host "lootarr runs at logon. Data: $data  Web UI: http://localhost:8090"
