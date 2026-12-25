# ZerolSTUN Windows 构建脚本（在 源码\Windows 目录下执行）
# 需要 Go 1.27+、Node/npm、wails3 CLI（go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0）
# 源码：源码\Windows\kernel（内核）与 源码\Windows\gui（GUI）；可执行与发布包输出到仓库 gui\ 与 gui\dist\
$ErrorActionPreference = 'Stop'
$winSrc = Split-Path -Parent $MyInvocation.MyCommand.Path
$guiSrc = Join-Path $winSrc 'gui'
$kernelSrc = Join-Path $winSrc 'kernel'
$sourceRoot = Split-Path -Parent $winSrc
$repoRoot = Split-Path -Parent $sourceRoot
$guiRoot = Join-Path $repoRoot 'gui'
$ver = '4.6.0'
$wailsBin = Join-Path $env:USERPROFILE 'go\bin'
if (Test-Path $wailsBin) { $env:Path = "$wailsBin;$env:Path" }

if (-not (Test-Path $guiSrc)) { throw "源码目录不完整：缺少 $guiSrc" }

Push-Location (Join-Path $guiSrc 'frontend')
try {
  if (-not (Test-Path 'node_modules')) { npm ci; if ($LASTEXITCODE -ne 0) { throw 'npm ci failed' } }
  npm run build
  if ($LASTEXITCODE -ne 0) { throw 'frontend build failed' }
} finally { Pop-Location }

Push-Location (Join-Path $guiSrc 'build')
try {
  wails3 generate syso -arch amd64 -icon windows/icon.ico -manifest windows/wails.exe.manifest -info windows/info.json -out ../wails_windows_amd64.syso
  if ($LASTEXITCODE -ne 0) { throw 'syso generation failed' }
} finally { Pop-Location }

# 代码签名证书（自签名；在 CurrentUser\My 查找 CN=初柊, O=ZerolOwO 的代码签名证书）
$signCert = $null
try {
  $signCert = Get-ChildItem Cert:\CurrentUser\My -CodeSigningCert -ErrorAction SilentlyContinue |
    Where-Object { $_.HasPrivateKey -and $_.Subject -like '*O=ZerolOwO*' } |
    Sort-Object NotAfter -Descending | Select-Object -First 1
} catch {}
function Sign-PeFile([string]$Path) {
  if (-not (Test-Path $Path)) { return }
  if (-not $signCert) { Write-Warning "未找到代码签名证书（CN=初柊, O=ZerolOwO），跳过签名：$Path"; return }
  $sig = Get-AuthenticodeSignature -FilePath $Path
  if ($sig.SignerCertificate -and $sig.SignerCertificate.Thumbprint -eq $signCert.Thumbprint) { return }
  $res = Set-AuthenticodeSignature -FilePath $Path -Certificate $signCert -HashAlgorithm SHA256
  if ($res.Status -ne 'Valid') { Write-Warning "代码签名 $Path 状态：$($res.Status) - $($res.StatusMessage)" } else { Write-Host "signed: $Path" }
}

# 内核为闭源组件：公开仓库不含 kernel 源码；有内核源码时重编，否则使用 Release 提供并放到 core\zerolstun.exe 的二进制
$kernel = Join-Path $repoRoot 'core\zerolstun.exe'
if (Test-Path (Join-Path $kernelSrc 'go.mod')) {
  New-Item -ItemType Directory -Force -Path (Join-Path $repoRoot 'core') | Out-Null
  Push-Location $kernelSrc
  try {
    go build -trimpath -ldflags '-s -w' -o $kernel .\cmd\zerolstun
    if ($LASTEXITCODE -ne 0) { throw 'kernel build failed' }
  } finally { Pop-Location }
} elseif (-not (Test-Path $kernel)) {
  throw '缺少 core\zerolstun.exe：请从 Releases 便携包取出 core\zerolstun.exe 放到仓库根 core\zerolstun.exe 后重试'
} else {
  Write-Host "未包含内核源码：使用已有内核二进制 $kernel"
}
Sign-PeFile $kernel
$kernelHash = (Get-FileHash $kernel -Algorithm SHA256).Hash
$coreDir = Join-Path $guiRoot 'core'
New-Item -ItemType Directory -Force -Path $coreDir | Out-Null
Copy-Item $kernel (Join-Path $coreDir 'zerolstun.exe') -Force

Push-Location $guiSrc
try {
  $env:GOSUMDB = 'off'
  $env:GOPROXY = 'https://goproxy.cn,direct'
  New-Item -ItemType Directory -Force -Path bin | Out-Null
  $ldflags = "-w -s -H windowsgui -X zerolstun_gui/internal/config.ExpectedKernelSHA256=$kernelHash"
  go build -tags production -trimpath -buildvcs=false -ldflags $ldflags -o bin\ZerolSTUN.exe .
  if ($LASTEXITCODE -ne 0) { throw 'go build failed' }
  Remove-Item (Join-Path $guiSrc 'wails_windows_amd64.syso') -ErrorAction SilentlyContinue
} finally { Pop-Location }
Sign-PeFile (Join-Path $guiSrc 'bin\ZerolSTUN.exe')

# 主程序放 GUI 根目录，并在仓库顶层放一份（方便直接运行；源码目录外）
Copy-Item (Join-Path $guiSrc 'bin\ZerolSTUN.exe') (Join-Path $guiRoot 'ZerolSTUN.exe') -Force
try {
  Copy-Item (Join-Path $guiSrc 'bin\ZerolSTUN.exe') (Join-Path $repoRoot 'ZerolSTUN.exe') -Force -ErrorAction Stop
} catch {
  Write-Warning "顶层 ZerolSTUN.exe 正在运行，未能覆盖（关闭后重跑 build.ps1 即可）：$($_.Exception.Message)"
}

# 组装便携发布目录 + zip 到 gui\dist\
$distRoot = Join-Path $guiRoot 'dist'
$stageName = "ZerolSTUN-v$ver-win64"
$stage = Join-Path $distRoot $stageName
New-Item -ItemType Directory -Force -Path $distRoot | Out-Null
if (Test-Path $stage) { Remove-Item -Recurse -Force $stage }
New-Item -ItemType Directory -Force -Path $stage | Out-Null
Copy-Item (Join-Path $guiRoot 'ZerolSTUN.exe') (Join-Path $stage 'ZerolSTUN.exe') -Force
$stageCore = Join-Path $stage 'core'
New-Item -ItemType Directory -Force -Path $stageCore | Out-Null
Copy-Item (Join-Path $coreDir 'zerolstun.exe') (Join-Path $stageCore 'zerolstun.exe') -Force
Copy-Item (Join-Path $guiRoot 'README.md') (Join-Path $stage 'README.md') -Force
Copy-Item (Join-Path $guiRoot '使用说明.md') (Join-Path $stage '使用说明.md') -Force
$ndDst = Join-Path $stage 'ZerolSTUNData'
New-Item -ItemType Directory -Force -Path $ndDst | Out-Null
Get-ChildItem (Join-Path $guiRoot 'ZerolSTUNData') -File | Where-Object { $_.Name -ne 'brand_icon.png' } | ForEach-Object {
  Copy-Item $_.FullName (Join-Path $ndDst $_.Name) -Force
}

# 外置 STUN 服务器配置：仓库根的 stun_servers.txt 同步到 GUI 根与便携包（安装包也会带上）
$serverCfg = Join-Path $repoRoot 'stun_servers.txt'
if (Test-Path $serverCfg) {
  Copy-Item $serverCfg (Join-Path $guiRoot 'stun_servers.txt') -Force
  Copy-Item $serverCfg (Join-Path $stage 'stun_servers.txt') -Force
}

$sumLines = @()
Get-ChildItem $stage -Recurse -File | Sort-Object FullName | ForEach-Object {
  $rel = $_.FullName.Substring($stage.Length + 1) -replace '\\', '/'
  $sumLines += ("{0}  {1}" -f (Get-FileHash $_.FullName -Algorithm SHA256).Hash, $rel)
}
Set-Content -Path (Join-Path $stage 'SHA256SUMS.txt') -Value $sumLines -Encoding utf8

$zipName = "$stageName.zip"
$zip = Join-Path $distRoot $zipName
if (Test-Path $zip) { Remove-Item $zip -Force }
Compress-Archive -Path $stage -DestinationPath $zip -CompressionLevel Optimal
$zipHash = (Get-FileHash $zip -Algorithm SHA256).Hash
Set-Content -Path "$zip.sha256" -Value ("$zipHash  $zipName") -Encoding ascii

$exeHash = (Get-FileHash (Join-Path $guiRoot 'ZerolSTUN.exe') -Algorithm SHA256).Hash
Write-Host "built: $(Join-Path $guiRoot 'ZerolSTUN.exe')"
Write-Host "exe sha256: $exeHash"
Write-Host "kernel sha256: $kernelHash"
Write-Host "package: $zip"
Write-Host "zip sha256: $zipHash"
