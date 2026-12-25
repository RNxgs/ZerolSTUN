# 打包 ZerolSTUN NSIS 安装包（在 源码\Windows\installer 目录下执行）
# 前置：gui\dist\ZerolSTUN-v4.6.0-win64\ 已由 源码\Windows\build.ps1 生成
# 输出：gui\dist\ZerolSTUN-Setup-v4.6.0-win64.exe + .sha256
$ErrorActionPreference = 'Stop'
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$winSrc = Split-Path -Parent $here
$sourceRoot = Split-Path -Parent $winSrc
$repoRoot = Split-Path -Parent $sourceRoot
$guiRoot = Join-Path $repoRoot 'gui'
$ver = '4.6.0'
$stage = Join-Path $guiRoot "dist\ZerolSTUN-v$ver-win64"
if (-not (Test-Path (Join-Path $stage 'ZerolSTUN.exe'))) {
  Write-Host '未找到便携包目录，先调用 build.ps1 构建...'
  & (Join-Path $winSrc 'build.ps1')
}
if (-not (Test-Path (Join-Path $stage 'ZerolSTUN.exe'))) { throw "缺少便携包目录：$stage" }
$cmd = Get-Command makensis -ErrorAction SilentlyContinue
if ($cmd) { $makensis = $cmd.Source } else { throw '未找到 makensis.exe（NSIS，请加入 PATH）' }
$outName = "ZerolSTUN-Setup-v$ver-win64.exe"
$outFile = Join-Path $guiRoot "dist\$outName"
if (Test-Path $outFile) { Remove-Item -LiteralPath $outFile -Force }
Push-Location $here
try {
  & $makensis "/DSTAGE=$stage" "/DOUTFILE=$outFile" "/DVERSION=$ver" 'installer.nsi'
  if ($LASTEXITCODE -ne 0) { throw "makensis 失败（退出码 $LASTEXITCODE）" }
} finally { Pop-Location }
# 安装包代码签名（自签名证书；在 CurrentUser\My 查找 CN=初柊, O=ZerolOwO）
$signCert = $null
try {
  $signCert = Get-ChildItem Cert:\CurrentUser\My -CodeSigningCert -ErrorAction SilentlyContinue |
    Where-Object { $_.HasPrivateKey -and $_.Subject -like '*O=ZerolOwO*' } |
    Sort-Object NotAfter -Descending | Select-Object -First 1
} catch {}
if ($signCert) {
  $res = Set-AuthenticodeSignature -FilePath $outFile -Certificate $signCert -HashAlgorithm SHA256
  if ($res.Status -ne 'Valid') { Write-Warning "安装包代码签名状态：$($res.Status) - $($res.StatusMessage)" } else { Write-Host "signed: $outFile" }
} else {
  Write-Warning '未找到代码签名证书（CN=初柊, O=ZerolOwO），跳过安装包签名'
}
$hash = (Get-FileHash -LiteralPath $outFile -Algorithm SHA256).Hash
Set-Content -Path "$outFile.sha256" -Value ("$hash  $outName") -Encoding ascii
$size = (Get-Item -LiteralPath $outFile).Length
Write-Host "installer: $outFile ($size bytes)"
Write-Host "sha256: $hash"
