# 编译 Baozi 的 Inno Setup 安装器（installer/baozi.iss）。
#
# 用法：
#   pwsh tools/build-installer.ps1                 # 版本号自动从 git describe 取
#   pwsh tools/build-installer.ps1 -Version 0.4.6  # 手动指定版本
#   pwsh tools/build-installer.ps1 -Check          # 只编译不产出（CI 校验用）
#
# 前提：
#   - dist/ 里有三个 exe（先跑 tools/build.ps1）
#   - 装了 Inno Setup 6（ISCC.exe 在 PATH、Chocolatey 或默认安装路径之一）
#
# 产出：dist/baozi-<版本>-setup.exe

[CmdletBinding()]
param(
    [string]$Version = "",
    [switch]$Check
)

$ErrorActionPreference = "Stop"
$RepoRoot = Split-Path -Parent $PSScriptRoot
$Iss = Join-Path $RepoRoot "installer\baozi.iss"
$Dist = Join-Path $RepoRoot "dist"

# --- 版本号：参数 > git describe > 0.0.0 ---
if (-not $Version) {
    try {
        # 形如 v0.4.6 或 v0.4.6-3-gabc1234；取 tag 部分并去掉 v 前缀
        $Version = (git -C $RepoRoot describe --tags --abbrev=0 2>$null) -replace '^v', ''
    } catch { $Version = "" }
    if (-not $Version) {
        $Version = (git -C $RepoRoot describe --tags 2>$null) -replace '^v', '' -replace '-.*$', ''
    }
}
if (-not $Version) { $Version = "0.0.0" }
Write-Host "==> 版本：$Version"

# --- 检查 dist/ 里的三个 exe ---
$Exes = @("baozi.exe", "baozi-hook.exe", "baozi-index.exe")
foreach ($exe in $Exes) {
    $p = Join-Path $Dist $exe
    if (-not (Test-Path $p)) {
        throw "缺少 $p —— 先运行 tools/build.ps1 生成三个 exe"
    }
}

# --- 找 ISCC.exe ---
function Find-Iscc {
    $cmd = Get-Command ISCC.exe -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    # Chocolatey（没装 choco 时这个环境变量不存在，跳过）
    if ($env:ChocolateyInstall) {
        $chy = Join-Path $env:ChocolateyInstall "tools\innosetup\ISCC.exe"
        if (Test-Path $chy) { return $chy }
    }
    # 默认安装路径（64 位与 32 位、各版本目录）
    foreach ($base in @("${env:ProgramFiles(x86)}\Inno Setup 6", "$env:ProgramFiles\Inno Setup 6")) {
        $p = Join-Path $base "ISCC.exe"
        if (Test-Path $p) { return $p }
    }
    foreach ($d in (Get-ChildItem "${env:ProgramFiles(x86)}", "$env:ProgramFiles" -Filter "Inno Setup *" -Directory -ErrorAction SilentlyContinue)) {
        $p = Join-Path $d.FullName "ISCC.exe"
        if (Test-Path $p) { return $p }
    }
    # 自定义安装位置（winget/注册表里登记的 InstallLocation，如 C:\Tools\InnoSetup）
    foreach ($hive in @("HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall",
                        "HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall",
                        "HKCU:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall")) {
        Get-ChildItem $hive -ErrorAction SilentlyContinue | ForEach-Object {
            $rp = Get-ItemProperty $_.PSPath -ErrorAction SilentlyContinue
            if ($rp.DisplayName -like "*Inno Setup*" -and $rp.InstallLocation) {
                $cand = Join-Path $rp.InstallLocation "ISCC.exe"
                if (Test-Path $cand) { return $cand }
            }
        }
    }
    return $null
}

$Isc = @(Find-Iscc) | Where-Object { $_ } | Select-Object -First 1
# 注册表里的 InstallLocation 可能带尾随空格/反斜杠，Find-Iscc 拼出来的路径就跟着带上。
# 带尾随空格的路径用 & 调用时 PowerShell 不报错也不执行，$LASTEXITCODE 还是空的——
# 现场就是"编译失败（退出码 ）"这种没头没尾的话。
if ($Isc) { $Isc = "$Isc".Trim() }
if (-not $Isc) {
    throw @"
找不到 Inno Setup 6 的 ISCC.exe。
  Windows: winget install JRSoftware.InnoSetup
  CI:      choco install innosetup
"@
}
Write-Host "==> ISCC：$Isc"

# --- 生成 iss 的临时副本：替换版本号占位符 ---
# 副本必须留在 installer\ 目录里：ISCC 按脚本所在目录解析相对路径，
# [Files] 的 ..\dist、[Languages] 的 ChineseSimplified.isl 才找得到。
# 编译完在 finally 里删掉。
$Tmp = Join-Path (Split-Path -Parent $Iss) "baozi-built.iss"
$CheckOut = Join-Path $env:TEMP "baozi-iss-check"
# 上一次校验可能因为文件被占用没删掉（见 finally），开头先清一遍。
if ($Check -and (Test-Path $CheckOut)) {
    try { Remove-Item $CheckOut -Recurse -Force -ErrorAction Stop } catch { }
}
try {
    # 读进来按 UTF-8（PowerShell 5.1 的 Get-Content 不带 -Encoding 会按 ANSI 读）；
    # 写回时带 BOM——Inno Setup 6 对无 BOM 的 UTF-8 同样会按 ANSI 读，
    # 带 BOM 才能保证中文描述正常。
    $Content = [System.IO.File]::ReadAllText($Iss, [System.Text.Encoding]::UTF8)
    $Content = $Content -replace '#define MyAppVersion "0\.0\.0"', ('#define MyAppVersion "' + $Version + '"')
    [System.IO.File]::WriteAllText($Tmp, $Content, (New-Object System.Text.UTF8Encoding($true)))

    # 注意不能叫 $Args（PowerShell 保留变量）
    $IscArgs = @()
    if ($Check) {
        # /Qp 只是"安静编译"，ISCC 照样会把安装包写出来；显式指到 TEMP，别让
        # dist 里凭空多一个 baozi-<版本>-setup.exe，让人以为已经打好包了。
        # （ISCC 没有"只校验不产出"的选项，所以这份 17MB 临时文件删不干净时
        # 下次编译会覆盖同一份，不会越积越多。）
        $IscArgs += "/Qp"
        $IscArgs += ("/O" + $CheckOut)
    }
    $IscArgs += $Tmp

    Write-Host "==> 编译安装器（$(if ($Check) {'校验模式'} else {"输出到 $Dist"})）"
    & $Isc @IscArgs
    if ($LASTEXITCODE -ne 0) {
        throw "ISCC 编译失败（退出码 $LASTEXITCODE）"
    }
    if (-not $Check) {
        $Out = Join-Path $Dist ("baozi-$Version-setup.exe")
        if (Test-Path $Out) {
            $Size = [math]::Round((Get-Item $Out).Length / 1MB, 1)
            Write-Host "==> 完成：$Out（$Size MB）"
        } else {
            Write-Warning "编译成功但没在 $Dist 找到 baozi-$Version-setup.exe，请检查 OutputDir 设置"
        }
    } else {
        Write-Host "==> 校验通过"
    }
} finally {
    Remove-Item $Tmp -ErrorAction SilentlyContinue
    if ($Check) {
        # ISCC 刚退出时安装包句柄还没放（杀软也会顺手扫一遍 17MB 的新 exe），
        # 直接删会报"正由另一进程使用"。重试几次，删不掉就算了 —— 下次跑
        # -Check 时开头会先清一遍。
        for ($i = 0; $i -lt 5; $i++) {
            try { Remove-Item $CheckOut -Recurse -Force -ErrorAction Stop; break }
            catch { Start-Sleep -Milliseconds 500 }
        }
    }
}