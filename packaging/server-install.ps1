# Cài SERVER (dashboard + nhận báo cáo) như DỊCH VỤ Windows tự khởi động.
# PHẢI chạy PowerShell "Run as Administrator". Chạy lại để CẬP NHẬT.
#
# Tải file về rồi chạy:
#   .\server-install.ps1 -Pass 'MAT-KHAU-ADMIN' [-Port 8080] [-Token 'CHUOI'] [-Src <URL|thư-mục>]
#
# (Windows PowerShell 5.1 nếu lỗi TLS thì thêm: [Net.ServicePointManager]::SecurityProtocol=[Net.SecurityProtocolType]::Tls12)
param(
  [Parameter(Mandatory = $true)][string]$Pass,
  [int]$Port = 8080,
  [string]$Token = "",
  [string]$Src = ""
)
$ErrorActionPreference = "Stop"
$Repo = "duclqDev99/network-monitor"

$admin = ([Security.Principal.WindowsPrincipal] [Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $admin) { throw "Hãy mở PowerShell bằng 'Run as Administrator' rồi chạy lại." }

$arch = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
$dataDir = "C:\ProgramData\ip-mang-server"
$dlDir   = Join-Path $dataDir "download"
New-Item -ItemType Directory -Force -Path $dlDir | Out-Null
$dest = "C:\Program Files\ip-mang-server\ip-mang-server.exe"
New-Item -ItemType Directory -Force -Path (Split-Path $dest) | Out-Null

function Fetch($asset, $out) {
  if (-not $Src) { $u = "https://github.com/$Repo/releases/latest/download/$asset" }
  elseif ($Src -match "://") { $u = "$Src/$asset" }
  else { Copy-Item (Join-Path $Src $asset) $out -Force; return }
  Invoke-WebRequest -Uri $u -OutFile $out -UseBasicParsing
}

Write-Host "→ Tải server-windows-$arch.exe"
$tmp = Join-Path $env:TEMP "server-windows-$arch.exe"
Fetch "server-windows-$arch.exe" $tmp

if (Test-Path $dest) {
  Write-Host "→ Dừng dịch vụ server cũ để cập nhật…"
  & $dest stop      2>$null
  & $dest uninstall 2>$null
  Start-Sleep -Seconds 1
}
Copy-Item $tmp $dest -Force
Remove-Item $tmp -Force

Write-Host "→ Tải binary agent vào $dlDir"
foreach ($a in @("agent-darwin-amd64","agent-darwin-arm64","agent-linux-amd64","agent-linux-arm64","agent-windows-amd64.exe","agent-windows-arm64.exe")) {
  try { Fetch $a (Join-Path $dlDir $a) } catch { Write-Host "  (bỏ qua $a)" }
}

$dbPath = Join-Path $dataDir "data.json"
$svcArgs = @("install", "-addr", ":$Port", "-admin-pass", $Pass, "-db", $dbPath, "-download-dir", $dlDir)
if ($Token) { $svcArgs += @("-agent-token", $Token) }
Write-Host "→ Đăng ký dịch vụ server (cổng :$Port)"
& $dest @svcArgs

Write-Host ""
Write-Host "✓ Xong. Server chạy ngầm, tự bật cùng máy."
Write-Host "  Dashboard: http://<ip-máy-này>:$Port  (user: admin)"
