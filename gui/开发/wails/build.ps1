# ZerolSTUN（图形界面）构建脚本（在 gui\开发\wails 目录下执行）
# 需要 Go、Node/npm、wails3 CLI（go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0）
# 目录约定：源码在 gui\开发\wails；可执行在 gui 根（ZerolSTUN.exe）与 gui\core（zerolstun.exe）；
#           便携发布包输出到 gui\dist\ZerolSTUN-v4.6.0-win64.zip
$ErrorActionPreference = 'Stop'
$wailsRoot = Split-Path -Parent $MyInvocation.MyCommand.Path
$devDir = Split-Path -Parent $wailsRoot
$guiRoot = Split-Path -Parent $devDir
$repoRoot = Split-Path -Parent $guiRoot
$ver = '4.6.0'
$wailsBin = Join-Path $env:USERPROFILE 'go\bin'
if (Test-Path $wailsBin) { $env:Path = "$wailsBin;$env:Path" }

Push-Location (Join-Path $wailsRoot 'frontend')
try {
  if (-not (Test-Path 'node_modules')) { npm ci; if ($LASTEXITCODE -ne 0) { throw 'npm ci failed' } }
  npm run build
  if ($LASTEXITCODE -ne 0) { throw 'frontend build failed' }
} finally { Pop-Location }

Push-Location (Join-Path $wailsRoot 'build')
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

# 内核产物在仓库根 core\zerolstun.exe（源码在 开发\src）；不存在时自动构建；先签名再取预期哈希，GUI 启动前会校验该哈希
$kernel = Join-Path $repoRoot 'core\zerolstun.exe'
if (-not (Test-Path $kernel)) {
  $kernelSrc = Join-Path $repoRoot '开发\src'
  if (-not (Test-Path $kernelSrc)) {
    throw '缺少 core\zerolstun.exe：请从 Releases 下载发行包并取出 core\zerolstun.exe 放到 core\ 后重试'
  }
  Push-Location $kernelSrc
  try {
    New-Item -ItemType Directory -Force -Path (Join-Path $repoRoot 'core') | Out-Null
    go build -trimpath -o ..\..\core\zerolstun.exe .\cmd\zerolstun
    if ($LASTEXITCODE -ne 0) { throw 'kernel build failed' }
  } finally { Pop-Location }
}
Sign-PeFile $kernel
$kernelHash = (Get-FileHash $kernel -Algorithm SHA256).Hash
$coreDir = Join-Path $guiRoot 'core'
New-Item -ItemType Directory -Force -Path $coreDir | Out-Null
Copy-Item $kernel (Join-Path $coreDir 'zerolstun.exe') -Force

Push-Location $wailsRoot
try {
  $env:GOSUMDB = 'off'
  $env:GOPROXY = 'https://goproxy.cn,direct'
  New-Item -ItemType Directory -Force -Path bin | Out-Null
  $ldflags = "-w -s -H windowsgui -X zerolstun_gui/internal/config.ExpectedKernelSHA256=$kernelHash"
  go build -tags production -trimpath -buildvcs=false -ldflags $ldflags -o bin\ZerolSTUN.exe .
  if ($LASTEXITCODE -ne 0) { throw 'go build failed' }
  Remove-Item wails_windows_amd64.syso -ErrorAction SilentlyContinue
} finally { Pop-Location }
Sign-PeFile (Join-Path $wailsRoot 'bin\ZerolSTUN.exe')

# 主程序放 GUI 根目录，并在仓库顶层放一份（方便直接运行；源码目录外）
Copy-Item (Join-Path $wailsRoot 'bin\ZerolSTUN.exe') (Join-Path $guiRoot 'ZerolSTUN.exe') -Force
try {
  Copy-Item (Join-Path $wailsRoot 'bin\ZerolSTUN.exe') (Join-Path $repoRoot 'ZerolSTUN.exe') -Force -ErrorAction Stop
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
