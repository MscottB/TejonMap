param(
    [string]$VersionOverride = "",
    [switch]$SkipFrontend,
    [switch]$Installer,
    [switch]$DryRun
)

$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
Push-Location $RepoRoot
try {
    function Invoke-Git {
        param([string[]]$ArgsList)
        $out = & git -c "safe.directory=$RepoRoot" @ArgsList
        if ($LASTEXITCODE -ne 0) {
            $detail = ($out | Out-String).Trim()
            throw "git $($ArgsList -join ' ') failed (exit $LASTEXITCODE): $detail"
        }
        return ($out | Out-String).Trim()
    }

    # Compute Git metadata BEFORE touching wails.json temporarily.
    $versionFilePath = Join-Path $RepoRoot "VERSION"
    if (-not (Test-Path $versionFilePath)) {
        throw "VERSION file not found at $versionFilePath"
    }
    $rawVerFile = ([System.IO.File]::ReadAllText($versionFilePath, [System.Text.Encoding]::UTF8)).Trim()
    if ($rawVerFile -notmatch "^\d+\.\d+\.\d+$") {
        throw "Invalid VERSION format '$rawVerFile' (expected MAJOR.MINOR.PATCH)"
    }
    $baseVersion = $rawVerFile

    $gitCommit = Invoke-Git @("rev-parse", "--short", "HEAD")
    if (-not $gitCommit) {
        throw "git rev-parse --short HEAD returned empty commit SHA"
    }

    $dirtyStatus = Invoke-Git @("status", "--porcelain", "--untracked-files=no")
    $isDirty = [bool]($dirtyStatus)

    $gitVersion = $VersionOverride.Trim()
    if (-not $gitVersion) {
        $exactTag = (Invoke-Git @("tag", "--points-at", "HEAD") -split "`r?`n" | Select-Object -First 1).Trim()
        if (-not $isDirty -and $exactTag -match "^v(\d+\.\d+\.\d+)$") {
            # Exact clean vX.Y.Z tag uses X.Y.Z without commit suffix per AGENTS.md.
            $gitVersion = $Matches[1]
        } else {
            $gitVersion = if ($exactTag -match "^v?(\d+\.\d+\.\d+.*)$") { $Matches[1] } else { $baseVersion }
            if (-not $gitVersion.Contains($gitCommit)) {
                $gitVersion = "$gitVersion-$gitCommit"
            }
            if ($isDirty -and -not $gitVersion.EndsWith("-dirty")) {
                $gitVersion = "$gitVersion-dirty"
            }
        }
    } else {
        if ($gitVersion -match "^v(\d+\.\d+\.\d+.*)$") {
            $gitVersion = $Matches[1]
        } elseif ($gitVersion -notmatch "^\d+\.\d+\.\d+") {
            $gitVersion = "$baseVersion-$gitVersion"
        }
    }

    $dirtyFlag = if ($isDirty -or $gitVersion.EndsWith("-dirty")) { "true" } else { "false" }
    $buildDate = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")

    $winVersion = $baseVersion
    if ($gitVersion -match "^v?(\d+\.\d+\.\d+)(?:[-+].*)?$") {
        $winVersion = $Matches[1]
    }

    $ldflags = "-X 'tejonmap/internal/buildinfo.Version=$gitVersion' " +
               "-X 'tejonmap/internal/buildinfo.Commit=$gitCommit' " +
               "-X 'tejonmap/internal/buildinfo.BuildDate=$buildDate' " +
               "-X 'tejonmap/internal/buildinfo.Dirty=$dirtyFlag'"

    Write-Host "TejonMap Build Info:"
    Write-Host "  GitVersion : $gitVersion"
    Write-Host "  WinVersion : $winVersion"
    Write-Host "  GitCommit  : $gitCommit"
    Write-Host "  BuildDate  : $buildDate"
    Write-Host "  Dirty      : $dirtyFlag"

    if ($DryRun) {
        Write-Host "  Ldflags    : $ldflags"
        return
    }

    $wailsBin = (Get-Command wails -ErrorAction SilentlyContinue | Select-Object -First 1 -ExpandProperty Source)
    if (-not $wailsBin) {
        $fallbackWails = Join-Path $env:USERPROFILE "go\bin\wails.exe"
        if (Test-Path $fallbackWails) {
            $wailsBin = $fallbackWails
        }
    }
    if (-not $wailsBin) {
        throw "wails executable not found in PATH or $env:USERPROFILE\go\bin\wails.exe"
    }

    $wailsJsonPath = Join-Path $RepoRoot "wails.json"
    $originalWailsJson = [System.IO.File]::ReadAllText($wailsJsonPath, [System.Text.Encoding]::UTF8)

    try {
        $parsed = $originalWailsJson | ConvertFrom-Json
        if ($parsed.info) {
            $parsed.info.productVersion = $winVersion
            $updatedJson = ($parsed | ConvertTo-Json -Depth 10)
            [System.IO.File]::WriteAllText($wailsJsonPath, $updatedJson, [System.Text.UTF8Encoding]::new($false))
        }

        $wailsArgs = @("build", "-trimpath", "-ldflags", $ldflags)
        if ($SkipFrontend) {
            $wailsArgs += "-s"
        }

        # Force Wails to regenerate icon.ico from build/appicon.png. info.json is tracked on purpose:
        # Wails' default template omits FileVersion and product_version, so .NET-based tools read the version as empty.
        foreach ($staleFile in @("build\windows\icon.ico")) {
            $stalePath = Join-Path $RepoRoot $staleFile
            if (Test-Path $stalePath) {
                Remove-Item $stalePath -Force
            }
        }

        & $wailsBin @wailsArgs
        if ($LASTEXITCODE -ne 0) {
            throw "wails build failed with exit code $LASTEXITCODE"
        }

        if ($Installer) {
            $makensis = (Get-Command makensis -ErrorAction SilentlyContinue | Select-Object -First 1 -ExpandProperty Source)
            if (-not $makensis) {
                foreach ($candidate in @(
                    "C:\Program Files (x86)\NSIS\makensis.exe",
                    "C:\Program Files\NSIS\makensis.exe"
                )) {
                    if (Test-Path $candidate) {
                        $makensis = $candidate
                        break
                    }
                }
            }
            if (-not $makensis) {
                throw "makensis.exe not found. Install NSIS (e.g. 'winget install NSIS.NSIS' or 'choco install nsis') to build the Windows installer."
            }

            $nsiScript = Join-Path $RepoRoot "build\windows\installer\tejonmap.nsi"
            $installerOut = Join-Path $RepoRoot "build\bin\TejonMap-$gitVersion-windows-amd64-setup.exe"
            $nsisArgs = @(
                "/V2",
                "/INPUTCHARSET", "UTF8",
                "/DAPP_VERSION=$gitVersion",
                "/DWIN_VERSION=$winVersion.0",
                "/DWIN_VERSION_SHORT=$winVersion",
                "/DEXE_PATH=..\..\bin\TejonMap.exe",
                "/DOUT_FILE=$installerOut",
                $nsiScript
            )
            Write-Host "Building custom NSIS installer -> $installerOut"
            & $makensis @nsisArgs
            if ($LASTEXITCODE -ne 0) {
                throw "makensis failed with exit code $LASTEXITCODE"
            }
        }

        # Best-effort Windows Explorer icon cache refresh (including 16x16 List view).
        try {
            $exePath = Join-Path $RepoRoot "build\bin\TejonMap.exe"
            Add-Type -Namespace Win32Shell -Name Native -MemberDefinition @'
                [System.Runtime.InteropServices.DllImport("shell32.dll", CharSet = System.Runtime.InteropServices.CharSet.Unicode)]
                public static extern void SHChangeNotify(int wEventId, uint uFlags, string dwItem1, System.IntPtr dwItem2);
'@ -ErrorAction SilentlyContinue
            if (Test-Path $exePath) {
                [Win32Shell.Native]::SHChangeNotify(0x00002000, 0x0005, $exePath, [IntPtr]::Zero)
            }
            [Win32Shell.Native]::SHChangeNotify(0x08000000, 0x0000, $null, [IntPtr]::Zero)
            $ie4 = Get-Command ie4uinit.exe -ErrorAction SilentlyContinue
            if ($ie4) {
                & $ie4.Source -show | Out-Null
            }
        } catch {
            # Non-fatal outside interactive Windows shells
        }
    }
    finally {
        [System.IO.File]::WriteAllText($wailsJsonPath, $originalWailsJson, [System.Text.UTF8Encoding]::new($false))
    }
}
finally {
    Pop-Location
}
