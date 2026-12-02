param(
    [string]$VersionOverride = "",
    [switch]$SkipFrontend,
    [switch]$DryRun
)

$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
Push-Location $RepoRoot
try {
    function Invoke-Git {
        param([string[]]$ArgsList)
        $prevPref = $ErrorActionPreference
        $ErrorActionPreference = "Continue"
        try {
            $out = & git -c "safe.directory=$RepoRoot" @ArgsList 2>$null
            if ($LASTEXITCODE -ne 0) {
                return ""
            }
            return ($out | Out-String).Trim()
        } finally {
            $ErrorActionPreference = $prevPref
        }
    }

    # Compute Git metadata BEFORE touching wails.json temporarily.
    $versionFilePath = Join-Path $RepoRoot "VERSION"
    $baseVersion = "1.0.0"
    if (Test-Path $versionFilePath) {
        $rawVerFile = ([System.IO.File]::ReadAllText($versionFilePath, [System.Text.Encoding]::UTF8)).Trim()
        if ($rawVerFile -match "^\d+\.\d+\.\d+$") {
            $baseVersion = $rawVerFile
        }
    }

    $gitCommit = Invoke-Git @("rev-parse", "--short", "HEAD")
    if (-not $gitCommit) {
        $gitCommit = "unknown"
    }

    $dirtyStatus = Invoke-Git @("status", "--porcelain")
    $isDirty = [bool]($dirtyStatus)

    $gitVersion = $VersionOverride.Trim()
    if (-not $gitVersion) {
        $exactTag = (Invoke-Git @("tag", "--points-at", "HEAD") -split "`r?`n" | Select-Object -First 1).Trim()
        if ($exactTag -match "^v?(\d+\.\d+\.\d+.*)$") {
            $gitVersion = $Matches[1]
        } else {
            $gitVersion = $baseVersion
        }
        if ($gitCommit -ne "unknown") {
            if (-not $gitVersion.Contains($gitCommit)) {
                $gitVersion = "$gitVersion-$gitCommit"
            }
        } elseif ($gitVersion -match "^\d+\.\d+\.\d+$") {
            $gitVersion = "$gitVersion-dev"
        }
        if ($isDirty -and -not $gitVersion.EndsWith("-dirty")) {
            $gitVersion = "$gitVersion-dirty"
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

        $wailsArgs = @("build", "-ldflags", $ldflags)
        if ($SkipFrontend) {
            $wailsArgs += "-s"
        }

        # Force Wails to regenerate icon.ico and info.json from build/appicon.png and wails.json.
        foreach ($staleFile in @("build\windows\icon.ico", "build\windows\info.json")) {
            $stalePath = Join-Path $RepoRoot $staleFile
            if (Test-Path $stalePath) {
                Remove-Item $stalePath -Force
            }
        }

        & $wailsBin @wailsArgs
        if ($LASTEXITCODE -ne 0) {
            throw "wails build failed with exit code $LASTEXITCODE"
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
