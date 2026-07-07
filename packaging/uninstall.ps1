# Gỡ agent trên Windows. Chạy bằng 'Run as Administrator'.
$ErrorActionPreference = "SilentlyContinue"
$dest = "C:\Program Files\ip-mang-agent\ip-mang-agent.exe"
if (Test-Path $dest) {
  & $dest uninstall
  Remove-Item "C:\Program Files\ip-mang-agent" -Recurse -Force
  Write-Host "✓ Đã gỡ dịch vụ và xoá binary."
} else {
  Write-Host "Không thấy $dest — có thể đã gỡ rồi."
}
