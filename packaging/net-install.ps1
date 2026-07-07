# Cài / cập nhật agent trên Windows bằng cách TẢI TỪ GITHUB — không cần copy app thủ công.
# PHẢI chạy PowerShell "Run as Administrator". Chạy lại để CẬP NHẬT lên bản mới.
#
# Cách nhanh nhất (agent tự dò tìm server trong LAN, không cần nhập gì):
#   [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
#   irm https://raw.githubusercontent.com/duclqDev99/network-monitor/main/packaging/net-install.ps1 | iex
# (Dòng TLS 1.2 là bắt buộc trên Windows PowerShell 5.1 — mặc định TLS 1.0 bị GitHub từ chối.)
#
# Muốn đặt sẵn server/token/tên: tải file về rồi chạy với tham số:
#   .\net-install.ps1 -Server http://192.168.0.190:8080 -Token abc -Name "Nguyen Van A"
param(
  [string]$Server = "",
  [string]$Token  = "",
  [string]$Name   = ""
)
$ErrorActionPreference = "Stop"
$Repo = "duclqDev99/network-monitor"

# Kiểm tra quyền admin
$admin = ([Security.Principal.WindowsPrincipal] [Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $admin) { throw "Hãy mở PowerShell bằng 'Run as Administrator' rồi chạy lại." }

# Chọn binary theo kiến trúc
$arch  = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
$asset = "agent-windows-$arch.exe"
$url   = "https://github.com/$Repo/releases/latest/download/$asset"

$destDir = "C:\Program Files\ip-mang-agent"
New-Item -ItemType Directory -Force -Path $destDir | Out-Null
$dest = Join-Path $destDir "ip-mang-agent.exe"
$tmp  = Join-Path $env:TEMP $asset

Write-Host "→ Tải $asset (bản mới nhất) từ GitHub…"
Invoke-WebRequest -Uri $url -OutFile $tmp -UseBasicParsing

# exe đang chạy sẽ bị khoá → dừng & gỡ dịch vụ cũ trước khi thay file
if (Test-Path $dest) {
  Write-Host "→ Dừng dịch vụ cũ để cập nhật…"
  & $dest stop      2>$null
  & $dest uninstall 2>$null
  Start-Sleep -Seconds 1
}

Copy-Item $tmp $dest -Force
Remove-Item $tmp -Force

# -server là TUỲ CHỌN nhờ auto-discovery
$svcArgs = @("install")
if ($Server) { $svcArgs += @("-server", $Server) }
if ($Token)  { $svcArgs += @("-token",  $Token) }
if ($Name)   { $svcArgs += @("-name",   $Name) }
Write-Host "→ Đăng ký dịch vụ: ip-mang-agent $($svcArgs -join ' ')"
& $dest @svcArgs

Write-Host ""
Write-Host "✓ Xong. Agent chạy ngầm, tự bật cùng máy."
if (-not $Server) { Write-Host "  (Không đặt -Server → agent TỰ DÒ TÌM server trong LAN.)" }
Write-Host "  Nhân viên mở http://127.0.0.1:8787 để nhập tên."
