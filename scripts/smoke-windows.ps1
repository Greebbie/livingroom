# Installs the installer in dist\, starts the app the way a double-click on a
# .resident does, checks that it answers, quits it and uninstalls it. For CI
# or a throwaway Windows machine: it uses the real registry and data folder.
$ErrorActionPreference = 'Stop'
function Check($what, $ok) { if (-not $ok) { throw "failed: $what" }; Write-Host "ok: $what" }

$setup = (Get-ChildItem dist\LivingRoom-*-windows-setup.exe | Select-Object -First 1).FullName
$dir = "$env:LOCALAPPDATA\Programs\LivingRoom"
$exe = "$dir\LivingRoom.exe"
$run = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'

Start-Process $setup '/S' -Wait
Check 'installed' (Test-Path $exe)
Check 'association' ((Get-Item 'HKCU:\Software\Classes\.resident').GetValue('') -eq 'LivingRoom.resident')
Check 'not started at login' (-not ((Get-ItemProperty $run -ErrorAction SilentlyContinue).PSObject.Properties.Name -contains 'livingroom'))

$pack = Join-Path $env:RUNNER_TEMP 'scout.resident'
if (Test-Path $pack) { Remove-Item $pack }
go run ./cmd/livingroom pack build packs/zh/scout $pack
Check 'pack built' ($LASTEXITCODE -eq 0)
Start-Process $pack # through the file association

$state = $null
foreach ($i in 1..60) {
  try { $state = Invoke-RestMethod http://127.0.0.1:4317/api/state; break } catch { Start-Sleep 1 }
}
Check 'the core answers' ($null -ne $state)
Start-Sleep 8
Check 'one process' (@(Get-Process LivingRoom).Count -eq 1)
Check 'the web view started' (@(Get-Process msedgewebview2 -ErrorAction SilentlyContinue).Count -gt 0)

# What it looks like, for a person to judge.
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
$b = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
$im = New-Object System.Drawing.Bitmap $b.Width, $b.Height
[System.Drawing.Graphics]::FromImage($im).CopyFromScreen($b.Location, [System.Drawing.Point]::Empty, $b.Size)
$im.Save("$PWD\dist\windows-screenshot.png")

Start-Process $exe -Wait # a second start hands over and ends
Check 'still one process' (@(Get-Process LivingRoom).Count -eq 1)
Start-Process $exe '--quit' -Wait
foreach ($i in 1..20) { if (-not (Get-Process LivingRoom -ErrorAction SilentlyContinue)) { break }; Start-Sleep 1 }
Check 'quit' (-not (Get-Process LivingRoom -ErrorAction SilentlyContinue))
Get-Content "$env:APPDATA\LivingRoom\livingroom.log"

# _?= keeps the uninstaller from copying itself away, so that -Wait waits.
Start-Process "$dir\uninstall.exe" "/S _?=$dir" -Wait
Check 'uninstalled' (-not (Test-Path $exe))
Check 'association removed' (-not (Test-Path 'HKCU:\Software\Classes\LivingRoom.resident'))
Check 'data kept' (Test-Path "$env:APPDATA\LivingRoom\livingroom.db")
