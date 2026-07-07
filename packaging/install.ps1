# Cài agent chạy ngầm trên Windows. PHẢI chạy PowerShell "Run as Administrator".
# Cách dùng:  .\install.ps1 -Server http://192.168.1.10:8080 [-Token abc]
param(
  [Parameter(Mandatory = $true)][string]$Server,
  [string]$Token = ""
)
$ErrorActionPreference = "Stop"

# Kiểm tra quyền admin
$admin = ([Security.Principal.WindowsPrincipal] [Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $admin) { throw "Hãy mở PowerShell bằng 'Run as Administrator' rồi chạy lại." }

# Chọn binary theo kiến trúc
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
$bin  = "agent-windows-$arch.exe"
$dir  = Split-Path -Parent $MyInvocation.MyCommand.Path
$src  = Join-Path $dir $bin
if (-not (Test-Path $src)) { $src = Join-Path $dir "..\bin\release\$bin" }
if (-not (Test-Path $src)) { throw "Không tìm thấy '$bin'. Hãy chạy 'make release' trước." }

$destDir = "C:\Program Files\ip-mang-agent"
New-Item -ItemType Directory -Force -Path $destDir | Out-Null
$dest = Join-Path $destDir "ip-mang-agent.exe"
Write-Host "→ Cài $bin vào $dest"
Copy-Item $src $dest -Force

Write-Host "→ Đăng ký dịch vụ Windows (server: $Server)"
$svcArgs = @("install", "-server", $Server)
if ($Token) { $svcArgs += @("-token", $Token) }
& $dest @svcArgs

Write-Host ""
Write-Host "✓ Xong. Dịch vụ 'ip-mang-agent' đã chạy và tự bật cùng máy."
Write-Host "  Nhân viên mở http://127.0.0.1:8787 để nhập tên."
