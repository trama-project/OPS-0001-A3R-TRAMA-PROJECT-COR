param(
    [switch]$Uninstall
)

[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
$ErrorActionPreference = 'Stop'
$Repo = 'trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR'
$Binary = 'trama.exe'
$CustomDir = $env:TRAMA_INSTALL_DIR
$DefaultDir = Join-Path $env:LOCALAPPDATA 'Programs\trama'
if ($CustomDir) {
    $InstallDir = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($CustomDir)
} else {
    $InstallDir = $DefaultDir
}
$Version = if ($env:TRAMA_VERSION) { $env:TRAMA_VERSION } else { 'latest' }
$DownloadBase = $env:TRAMA_DOWNLOAD_BASE
$Target = Join-Path $InstallDir $Binary
$ScriptPath = $PSCommandPath
$CompletionStartMarker = '# >>> trama completion >>>'
$CompletionEndMarker = '# <<< trama completion <<<'
$PathStartMarker = '# >>> trama path >>>'
$PathEndMarker = '# <<< trama path <<<'

$ReleaseTable = @'
# >>> trama release table >>>
1.0.0 legacy 1 1 - 1 1 - 1
1.0.1 legacy 1 1 - 1 1 - 1
1.1.0 legacy 1 1 1 1 1 - 1
1.2.0 legacy 1 1 1 1 1 - 1
1.2.1 legacy 1 1 1 1 1 1 1
1.3.1 legacy 2 1 2 1 1 1 1
1.3.2 legacy 2 1 2 1 1 1 1
1.4.0 legacy 2 1 2 1 1 1 1
1.5.0 legacy 2 1 2 1 1 1 1
1.5.1 legacy 2 1 2 1 1 1 1
1.5.2 legacy 2 1 2 1 1 1 1
1.6.0 legacy 2 1 2 1 1 1 1
1.6.1 legacy 2 1 2 1 1 1 1
1.6.2 legacy 2 1 2 1 1 1 1
1.7.0 legacy 2 1 2 1 1 1 1
2.0.0 cherenkov 1 1 1 1 1 1 1
2.1.0 cherenkov 1 1 1 1 1 1 1
# <<< trama release table <<<
'@

function Fail([string]$Message) {
    throw $Message
}

function Get-UserPath {
    $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $false)
    if (-not $key) {
        return ''
    }
    try {
        $value = $key.GetValue('Path', '', [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
        if ($null -eq $value) { return '' }
        return [string]$value
    } finally {
        $key.Close()
    }
}

function Set-UserPath([string]$Value) {
    $key = [Microsoft.Win32.Registry]::CurrentUser.CreateSubKey('Environment')
    try {
        $key.SetValue('Path', $Value, [Microsoft.Win32.RegistryValueKind]::ExpandString)
    } finally {
        $key.Close()
    }
}

function Test-UserPathEntry([string]$UserPath, [string]$Directory) {
    if (-not $UserPath) { return $false }
    $wanted = $Directory.TrimEnd('\')
    foreach ($entry in $UserPath.Split(';')) {
        if ($entry -and ($entry.TrimEnd('\') -ieq $wanted)) {
            return $true
        }
    }
    return $false
}

function Add-UserPathEntry([string]$Directory) {
    $userPath = Get-UserPath
    if (Test-UserPathEntry $userPath $Directory) {
        Add-SessionPathEntry $Directory
        return $false
    }
    $newPath = if ($userPath) { $userPath.TrimEnd(';') + ';' + $Directory } else { $Directory }
    Set-UserPath $newPath
    Add-SessionPathEntry $Directory
    Broadcast-EnvironmentChange
    return $true
}

function Remove-UserPathEntry([string]$Directory) {
    $userPath = Get-UserPath
    Remove-SessionPathEntry $Directory
    if (-not $userPath) { return $false }
    $wanted = $Directory.TrimEnd('\')
    $kept = @()
    $removed = $false
    foreach ($entry in $userPath.Split(';')) {
        if ($entry -and ($entry.TrimEnd('\') -ieq $wanted)) {
            $removed = $true
            continue
        }
        if ($entry) { $kept += $entry }
    }
    if (-not $removed) { return $false }
    Set-UserPath ($kept -join ';')
    Broadcast-EnvironmentChange
    return $true
}

function Add-SessionPathEntry([string]$Directory) {
    if (-not (Test-UserPathEntry $env:Path $Directory)) {
        $current = $env:Path
        if ($current) {
            $env:Path = $current.TrimEnd(';') + ';' + $Directory
        } else {
            $env:Path = $Directory
        }
    }
}

function Remove-SessionPathEntry([string]$Directory) {
    $wanted = $Directory.TrimEnd('\')
    $kept = @()
    foreach ($entry in $env:Path.Split(';')) {
        if ($entry -and ($entry.TrimEnd('\') -ine $wanted)) {
            $kept += $entry
        }
    }
    $env:Path = $kept -join ';'
}

function Broadcast-EnvironmentChange {
    try {
        if (-not ('Trama.Win32' -as [type])) {
            Add-Type -Namespace Trama -Name Win32 -MemberDefinition @'
[DllImport("user32.dll", SetLastError = true, CharSet = CharSet.Auto)]
public static extern IntPtr SendMessageTimeout(IntPtr hWnd, uint Msg, UIntPtr wParam, string lParam, uint fuFlags, uint uTimeout, out UIntPtr lpdwResult);
'@
        }
        $result = [UIntPtr]::Zero
        [Trama.Win32]::SendMessageTimeout([IntPtr]0xffff, 0x1A, [UIntPtr]::Zero, 'Environment', 2, 5000, [ref]$result) | Out-Null
    } catch {
        Write-Host 'Warning: open a new terminal or sign out to pick up the PATH change.'
    }
}

function Get-Download([string]$Base, [string]$Name, [string]$OutFile) {
    if ($Base -and (Test-Path -LiteralPath $Base -PathType Container)) {
        Copy-Item -LiteralPath (Join-Path $Base $Name) -Destination $OutFile -Force
    } else {
        Invoke-WebRequest -UseBasicParsing -Uri "$Base/$Name" -OutFile $OutFile
    }
}

function Get-Sha256Hex([string]$Path) {
    $algorithm = $null
    $stream = $null
    try {
        $algorithm = [System.Security.Cryptography.SHA256]::Create()
        $stream = [System.IO.File]::Open($Path, [System.IO.FileMode]::Open, [System.IO.FileAccess]::Read, [System.IO.FileShare]::Read)
        $bytes = $algorithm.ComputeHash($stream)
        return ([System.BitConverter]::ToString($bytes) -replace '-', '').ToLowerInvariant()
    } finally {
        if ($null -ne $stream) { $stream.Dispose() }
        if ($null -ne $algorithm) { $algorithm.Dispose() }
    }
}

function Get-CompletionMode {
    $raw = [Environment]::GetEnvironmentVariable('TRAMA_COMPLETION')
    if ([string]::IsNullOrEmpty($raw)) { return 'ask' }
    switch ($raw.Trim().ToLowerInvariant()) {
        'yes' { return 'yes' }
        'no' { return 'no' }
        'ask' { return 'ask' }
        default { Fail "invalid TRAMA_COMPLETION value '$raw' (expected yes, no or ask)" }
    }
}

function Get-CompletionVersionSupport([string]$RequestedVersion) {
    if (-not $RequestedVersion -or $RequestedVersion -eq 'latest') { return 'ok' }
    $v = $RequestedVersion.Trim()
    if ($v.StartsWith('v') -or $v.StartsWith('V')) { $v = $v.Substring(1) }
    $m = [regex]::Match($v, '^(\d+)\.(\d+)(?:\.(\d+))?')
    if (-not $m.Success) { return 'ok' }
    $major = [int]$m.Groups[1].Value
    $minor = [int]$m.Groups[2].Value
    $patch = 0
    if ($m.Groups[3].Success) { $patch = [int]$m.Groups[3].Value }
    if (($major -lt 1) -or (($major -eq 1) -and ($minor -lt 5))) { return 'skip' }
    if (($major -eq 1) -and ($minor -eq 5) -and (($patch -eq 0) -or ($patch -eq 1))) { return 'warn' }
    return 'ok'
}

function Get-TramaReleaseRows {
    $rows = @()
    foreach ($raw in ($ReleaseTable -split "`r?`n")) {
        $line = $raw.Trim()
        if (-not $line) { continue }
        if ($line.StartsWith('#')) { continue }
        $parts = $line -split '\s+'
        if ($parts.Count -ne 9) {
            Fail "invalid release table row: $line"
        }
        $formats = @{
            loom = $parts[2]
            knowledge = $parts[3]
            mcp = $parts[4]
            pointer = $parts[5]
            state = $parts[6]
            ledger = $parts[7]
            config = $parts[8]
        }
        $rows += @{
            Version = $parts[0]
            Family = $parts[1]
            Formats = $formats
        }
    }
    return $rows
}

function Get-ReleaseFormatSummary([hashtable]$Row) {
    return "loom $($Row.Formats['loom']), knowledge $($Row.Formats['knowledge']), mcp $($Row.Formats['mcp']), pointer $($Row.Formats['pointer']), state $($Row.Formats['state']), ledger $($Row.Formats['ledger']), config $($Row.Formats['config'])"
}

function ConvertTo-TramaVersion([string]$Raw) {
    $value = ''
    if ($null -ne $Raw) { $value = $Raw.Trim() }
    if (($value -eq '') -or ($value.ToLowerInvariant() -eq 'latest')) {
        return @{ Latest = $true; Version = 'latest' }
    }
    if ($value.StartsWith('v') -or $value.StartsWith('V')) { $value = $value.Substring(1) }
    if ($value -notmatch '^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$') {
        Fail "invalid TRAMA_VERSION value '$Raw' (expected N.N.N with an optional -suffix, with or without a leading v)"
    }
    return @{ Latest = $false; Version = $value }
}

function Resolve-TramaSelection {
    $typeNames = @('loom', 'knowledge', 'mcp', 'pointer', 'state', 'ledger', 'config')
    $rawVersion = [Environment]::GetEnvironmentVariable('TRAMA_VERSION')
    $rawFamily = [Environment]::GetEnvironmentVariable('TRAMA_FAMILY')
    $rawFormats = [Environment]::GetEnvironmentVariable('TRAMA_FORMATS')
    $versionInfo = ConvertTo-TramaVersion $rawVersion

    $family = ''
    if ($rawFamily) {
        $family = $rawFamily.Trim().ToLowerInvariant()
        if (($family -ne '') -and ($family -ne 'cherenkov') -and ($family -ne 'legacy')) {
            Fail "invalid TRAMA_FAMILY value '$rawFamily' (expected cherenkov or legacy)"
        }
    }

    $pinVersions = @{}
    $pinFamilies = @{}
    $pinFamilySeen = ''
    $formatsMode = $false
    if ($rawFormats -and ($rawFormats.Trim() -ne '')) {
        $formatsMode = $true
        foreach ($entry in ($rawFormats -split ',')) {
            $e = $entry.Trim()
            if ($e -eq '') { continue }
            $eq = $e.IndexOf('=')
            if ($eq -lt 1) {
                Fail "invalid TRAMA_FORMATS entry '$e' (expected type=N, type=-N or type=family-N)"
            }
            $type = $e.Substring(0, $eq).Trim().ToLowerInvariant()
            $vraw = $e.Substring($eq + 1).Trim()
            if ($typeNames -notcontains $type) {
                Fail "invalid TRAMA_FORMATS entry '$e': unknown type '$type' (expected loom, knowledge, mcp, pointer, state, ledger or config)"
            }
            $v = $vraw.ToLowerInvariant()
            $pinFamily = ''
            $pinNum = ''
            if ($v -match '^([a-z]+)-([1-9][0-9]*)$') {
                $pinFamily = $Matches[1]
                $pinNum = $Matches[2]
                if (($pinFamily -ne 'cherenkov') -and ($pinFamily -ne 'legacy')) {
                    Fail "invalid TRAMA_FORMATS entry '$e': unknown family '$pinFamily' (expected cherenkov or legacy)"
                }
            } elseif ($v -match '^-([1-9][0-9]*)$') {
                $pinFamily = 'legacy'
                $pinNum = $Matches[1]
            } elseif ($v -match '^([1-9][0-9]*)$') {
                $pinFamily = ''
                $pinNum = $Matches[1]
            } else {
                Fail "invalid TRAMA_FORMATS entry '$e' (expected type=N, type=-N or type=family-N)"
            }
            if ($pinVersions.ContainsKey($type)) {
                if (($pinVersions[$type] -ne $pinNum) -or ($pinFamilies[$type] -ne $pinFamily)) {
                    Fail "TRAMA_FORMATS has conflicting values for $type; nothing was installed or changed."
                }
                continue
            }
            if ($pinFamily -ne '') {
                if (($family -ne '') -and ($pinFamily -ne $family)) {
                    Fail "TRAMA_FORMATS entry '$e' uses family '$pinFamily' but TRAMA_FAMILY is '$family'; nothing was installed or changed."
                }
                if (($pinFamilySeen -ne '') -and ($pinFamily -ne $pinFamilySeen)) {
                    Fail "TRAMA_FORMATS entries mix families '$pinFamilySeen' and '$pinFamily'; nothing was installed or changed."
                }
                $pinFamilySeen = $pinFamily
            }
            $pinVersions[$type] = $pinNum
            $pinFamilies[$type] = $pinFamily
        }
    }

    $fromTable = [bool]($family -or $formatsMode)
    if ($fromTable) {
        $constraintFamily = $family
        if ((-not $constraintFamily) -and $pinFamilySeen) { $constraintFamily = $pinFamilySeen }
        $rows = @(Get-TramaReleaseRows)
        $selected = $null
        $requestedRow = $null
        foreach ($row in $rows) {
            if (-not $versionInfo.Latest) {
                if ($row.Version -eq $versionInfo.Version) {
                    if (-not $requestedRow) { $requestedRow = $row }
                } else {
                    continue
                }
            }
            if ($constraintFamily -and ($row.Family -ne $constraintFamily)) { continue }
            $rowOk = $true
            foreach ($type in $typeNames) {
                if ($pinVersions.ContainsKey($type)) {
                    $cell = [string]$row.Formats[$type]
                    if (($cell -eq '-') -or ($cell -ne $pinVersions[$type])) {
                        $rowOk = $false
                        break
                    }
                }
            }
            if ($rowOk) { $selected = $row }
        }
        if ((-not $versionInfo.Latest) -and (-not $requestedRow)) {
            Fail "TRAMA_VERSION $($versionInfo.Version) is not in the release table; nothing was installed or changed."
        }
        if ((-not $versionInfo.Latest) -and (-not $selected)) {
            Fail "TRAMA_VERSION $($versionInfo.Version) is in the release table (family $($requestedRow.Family); $(Get-ReleaseFormatSummary $requestedRow)) and does not satisfy the requested pins; nothing was installed or changed."
        }
        if (-not $selected) {
            $requestedParts = @()
            if ($family) { $requestedParts += "TRAMA_FAMILY=$family" }
            if ($formatsMode) { $requestedParts += "TRAMA_FORMATS=$($rawFormats.Trim())" }
            $requestedText = $requestedParts -join ', '
            if (-not $requestedText) { $requestedText = 'no pins' }
            Fail "no release satisfies the requested pins ($requestedText); nothing was installed or changed."
        }
        $announcement = "Selected Trama $($selected.Version) (family $($selected.Family)): $(Get-ReleaseFormatSummary $selected)"
        $resolvedVersion = $selected.Version
    } else {
        $announcement = ''
        if ($versionInfo.Latest) {
            $resolvedVersion = 'latest'
        } else {
            $resolvedVersion = $versionInfo.Version
        }
    }

    return @{
        Version = $resolvedVersion
        Latest = $versionInfo.Latest
        FromTable = $fromTable
        Announcement = $announcement
        VersionSupport = (Get-CompletionVersionSupport $resolvedVersion)
    }
}

function Get-TramaDownloadBaseUrl([hashtable]$Selection) {
    $downloadBase = [Environment]::GetEnvironmentVariable('TRAMA_DOWNLOAD_BASE')
    if ($downloadBase) { return $downloadBase }
    if ($Selection.Version -eq 'latest') {
        return "https://github.com/$Repo/releases/latest/download"
    }
    return "https://github.com/$Repo/releases/download/v$($Selection.Version)"
}

function Format-SingleQuotedPath([string]$Value) {
    return "'" + $Value.Replace("'", "''") + "'"
}

function Get-UserPathAddCommand([string]$Directory) {
    $quoted = Format-SingleQuotedPath $Directory
    $command = '$key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey(''Environment'', $true); ' +
        '$path = $key.GetValue(''Path'', '''', [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames); ' +
        '$dir = ' + $quoted + '; ' +
        'if (@($path -split '';'' | ForEach-Object { $_.TrimEnd(''\'') }) -notcontains $dir.TrimEnd(''\'')) { ' +
        '$newPath = if ($path) { $path.TrimEnd('';'') + '';'' + $dir } else { $dir }; ' +
        '$key.SetValue(''Path'', $newPath, [Microsoft.Win32.RegistryValueKind]::ExpandString) }; ' +
        '$key.Close()'
    return $command
}

function Get-CurrentEngineKind {
    if (($PSVersionTable.PSEdition -eq 'Core') -or ($PSVersionTable.PSVersion.Major -ge 6)) {
        return 'pwsh'
    }
    return 'ps51'
}

function Get-CurrentExecutable {
    param(
        [string]$PowerShellHome = $PSHOME,
        [string]$ProcessPath = ''
    )
    $kind = Get-CurrentEngineKind
    $name = if ($kind -eq 'pwsh') { 'pwsh.exe' } else { 'powershell.exe' }
    $candidate = ''
    if ($PowerShellHome) {
        $candidate = Join-Path $PowerShellHome $name
        if (Test-Path -LiteralPath $candidate -PathType Leaf) {
            return $candidate
        }
    }
    if ($ProcessPath) { return $ProcessPath }
    try {
        $path = [System.Diagnostics.Process]::GetCurrentProcess().MainModule.FileName
        if ($path) { return $path }
    } catch {
    }
    try {
        $path = (Get-Process -Id $PID).Path
        if ($path) { return $path }
    } catch {
    }
    return $candidate
}

function Get-TargetEngines {
    $currentKind = Get-CurrentEngineKind
    $current = @{
        Kind = $currentKind
        Name = if ($currentKind -eq 'pwsh') { 'PowerShell 7' } else { 'PowerShell 5.1' }
        Exe = Get-CurrentExecutable
        Current = $true
    }
    $engines = @($current)

    $generic = $env:TRAMA_TEST_PROFILE
    $specific = $false
    if ($env:TRAMA_TEST_PROFILE_PS51 -or $env:TRAMA_TEST_PROFILE_PWSH) { $specific = $true }
    if ($generic -and -not $specific) {
        return $engines
    }

    $otherKind = if ($currentKind -eq 'pwsh') { 'ps51' } else { 'pwsh' }
    $otherName = if ($otherKind -eq 'pwsh') { 'pwsh.exe' } else { 'powershell.exe' }
    $candidates = @($otherName)
    if ($otherKind -eq 'pwsh') {
        $candidates += 'pwsh'
    } else {
        $candidates += 'powershell'
    }
    $found = $null
    foreach ($candidate in $candidates) {
        try {
            $command = Get-Command -Name $candidate -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        } catch {
            $command = $null
        }
        if ($command -and $command.Source) {
            $found = $command.Source
            break
        }
    }
    if ($found -and ($found -ine $current.Exe)) {
        $engines += @{
            Kind = $otherKind
            Name = if ($otherKind -eq 'pwsh') { 'PowerShell 7' } else { 'PowerShell 5.1' }
            Exe = $found
            Current = $false
        }
    }
    return $engines
}

function Get-EngineInfo([hashtable]$Engine) {
    $query = @'
$ErrorActionPreference = 'Stop'
Remove-Item Env:PSExecutionPolicyPreference -ErrorAction SilentlyContinue
$isPwsh = ($PSVersionTable.PSEdition -eq 'Core') -or ($PSVersionTable.PSVersion.Major -ge 6)
$override = $null
if ($isPwsh) { $override = $env:TRAMA_TEST_PROFILE_PWSH } else { $override = $env:TRAMA_TEST_PROFILE_PS51 }
if (-not $override) { $override = $env:TRAMA_TEST_PROFILE }
$profilePath = ''
if ($override) { $profilePath = [string]$override } else { $profilePath = [string]$PROFILE }
$scopes = @{}
foreach ($scopeName in @('MachinePolicy', 'UserPolicy', 'CurrentUser', 'LocalMachine', 'Process')) {
    $value = $null
    try { $value = Get-ExecutionPolicy -Scope $scopeName -ErrorAction SilentlyContinue } catch { $value = $null }
    if ($value) { $scopes[$scopeName] = [string]$value } else { $scopes[$scopeName] = 'Undefined' }
}
$effective = ''
try { $effective = [string](Get-ExecutionPolicy) } catch { $effective = '' }
$languageMode = 'Unknown'
try { $languageMode = [string]$ExecutionContext.SessionState.LanguageMode } catch { $languageMode = 'Unknown' }
$result = [ordered]@{
    version = [string]$PSVersionTable.PSVersion
    edition = [string]$PSVersionTable.PSEdition
    isPwsh = [bool]$isPwsh
    profile = $profilePath
    languageMode = $languageMode
    machinePolicy = $scopes['MachinePolicy']
    userPolicy = $scopes['UserPolicy']
    currentUser = $scopes['CurrentUser']
    localMachine = $scopes['LocalMachine']
    processScope = $scopes['Process']
    effective = $effective
}
$result | ConvertTo-Json -Compress
'@
    $bytes = [Text.Encoding]::Unicode.GetBytes($query)
    $encoded = [Convert]::ToBase64String($bytes)
    $psi = New-Object System.Diagnostics.ProcessStartInfo
    $psi.FileName = $Engine.Exe
    $psi.Arguments = "-NoProfile -NonInteractive -EncodedCommand $encoded"
    $psi.UseShellExecute = $false
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    $psi.CreateNoWindow = $true
    try { $psi.EnvironmentVariables.Remove('PSModulePath') } catch { }
    try { $psi.EnvironmentVariables.Remove('PSExecutionPolicyPreference') } catch { }
    $process = [System.Diagnostics.Process]::Start($psi)
    $stdout = $process.StandardOutput.ReadToEnd()
    $stderr = $process.StandardError.ReadToEnd()
    $process.WaitForExit()
    if ($process.ExitCode -ne 0 -or -not $stdout.Trim()) {
        throw "could not query $($Engine.Name) at $($Engine.Exe): $($stderr.Trim())"
    }
    $line = ($stdout -split "`r?`n" | Where-Object { $_.Trim() } | Select-Object -Last 1)
    $data = $line | ConvertFrom-Json
    return @{
        Version = [string]$data.version
        Edition = [string]$data.edition
        IsPwsh = [bool]$data.isPwsh
        Profile = [string]$data.profile
        LanguageMode = [string]$data.languageMode
        MachinePolicy = [string]$data.machinePolicy
        UserPolicy = [string]$data.userPolicy
        CurrentUser = [string]$data.currentUser
        LocalMachine = [string]$data.localMachine
        ProcessScope = [string]$data.processScope
        Effective = [string]$data.effective
    }
}

function Test-CompletionPolicy {
    param(
        [string]$MachinePolicy = 'Undefined',
        [string]$UserPolicy = 'Undefined',
        [string]$CurrentUser = 'Undefined',
        [string]$LocalMachine = 'Undefined',
        [string]$DefaultPolicy = '',
        [string]$LanguageMode = 'FullLanguage'
    )
    $isUndefined = {
        param([string]$Value)
        if (-not $Value) { return $true }
        $v = $Value.Trim()
        return ($v -eq '' -or $v -ieq 'Undefined')
    }
    $language = if ($LanguageMode) { $LanguageMode.Trim() } else { 'FullLanguage' }
    if ($language -ine 'FullLanguage') {
        return @{
            Allowed = $false
            Kind = 'language'
            Policy = $language
            Source = 'language'
            Reason = "PowerShell is running in $language mode (application control); profiles may not load."
            Command = ''
            Effect = ''
        }
    }
    $effective = ''
    $source = ''
    if (-not (& $isUndefined $MachinePolicy)) { $effective = $MachinePolicy.Trim(); $source = 'MachinePolicy' }
    elseif (-not (& $isUndefined $UserPolicy)) { $effective = $UserPolicy.Trim(); $source = 'UserPolicy' }
    elseif (-not (& $isUndefined $CurrentUser)) { $effective = $CurrentUser.Trim(); $source = 'CurrentUser' }
    elseif (-not (& $isUndefined $LocalMachine)) { $effective = $LocalMachine.Trim(); $source = 'LocalMachine' }
    else {
        if (-not (& $isUndefined $DefaultPolicy)) { $effective = $DefaultPolicy.Trim() } else { $effective = 'Restricted' }
        $source = 'default'
    }
    if ($source -eq 'MachinePolicy' -or $source -eq 'UserPolicy') {
        if ($effective -ieq 'Restricted' -or $effective -ieq 'AllSigned') {
            return @{
                Allowed = $false
                Kind = 'group'
                Policy = $effective
                Source = $source
                Reason = "PowerShell execution is blocked by group policy ($source = $effective)."
                Command = ''
                Effect = ''
            }
        }
    }
    switch ($effective.ToLowerInvariant()) {
        'remotesigned' {
            return @{ Allowed = $true; Kind = 'ok'; Policy = $effective; Source = $source; Reason = ''; Command = ''; Effect = '' }
        }
        'unrestricted' {
            return @{ Allowed = $true; Kind = 'ok'; Policy = $effective; Source = $source; Reason = ''; Command = ''; Effect = '' }
        }
        'bypass' {
            return @{ Allowed = $true; Kind = 'ok'; Policy = $effective; Source = $source; Reason = ''; Command = ''; Effect = '' }
        }
        'restricted' {
            return @{
                Allowed = $false
                Kind = 'policy'
                Policy = $effective
                Source = $source
                Reason = "The PowerShell execution policy ($effective, $source) does not allow loading profiles."
                Command = 'Set-ExecutionPolicy -Scope CurrentUser -ExecutionPolicy RemoteSigned'
                Effect = 'allows scripts created locally on this computer, including your profile, for your user; scripts downloaded from the Internet still need a signature or Unblock-File.'
            }
        }
        'allsigned' {
            return @{
                Allowed = $false
                Kind = 'policy'
                Policy = $effective
                Source = $source
                Reason = "The PowerShell execution policy ($effective, $source) only allows signed scripts and profiles."
                Command = 'Set-ExecutionPolicy -Scope CurrentUser -ExecutionPolicy RemoteSigned'
                Effect = 'allows scripts created locally on this computer, including your profile, for your user; scripts downloaded from the Internet still need a signature or Unblock-File.'
            }
        }
        default {
            return @{
                Allowed = $false
                Kind = 'policy'
                Policy = $effective
                Source = $source
                Reason = "The PowerShell execution policy ($effective, $source) does not allow loading profiles."
                Command = 'Set-ExecutionPolicy -Scope CurrentUser -ExecutionPolicy RemoteSigned'
                Effect = 'allows scripts created locally on this computer, including your profile, for your user; scripts downloaded from the Internet still need a signature or Unblock-File.'
            }
        }
    }
}

function Test-NetworkPath([string]$Path) {
    if (-not $Path) { return $false }
    return ($Path -match '^[\\/]{2}')
}

function Test-ProfileDownloaded([string]$Path) {
    if (-not (Test-Path -LiteralPath $Path -PathType Leaf)) { return $false }
    try {
        $stream = Get-Item -LiteralPath $Path -Stream 'Zone.Identifier' -ErrorAction Stop
        return ($null -ne $stream)
    } catch {
        return $false
    }
}

function Get-ProfileWriteProblem([string]$Path) {
    if (Test-Path -LiteralPath $Path -PathType Container) {
        return 'the profile path is a directory'
    }
    if (Test-Path -LiteralPath $Path) {
        $item = Get-Item -LiteralPath $Path -Force
        if (($item.Attributes -band [System.IO.FileAttributes]::ReadOnly) -ne 0) {
            return 'the profile file is read-only'
        }
        try {
            $stream = [System.IO.File]::Open($Path, [System.IO.FileMode]::Open, [System.IO.FileAccess]::Write, [System.IO.FileShare]::ReadWrite)
            $stream.Close()
        } catch {
            return "the profile file cannot be opened for writing ($($_.Exception.Message))"
        }
        return ''
    }
    $dir = Split-Path -Parent $Path
    while ($dir) {
        if (Test-Path -LiteralPath $dir -PathType Container) { break }
        if (Test-Path -LiteralPath $dir -PathType Leaf) {
            return "the profile path has a file where a folder is expected ($dir)"
        }
        $parent = Split-Path -Parent $dir
        if (-not $parent -or $parent -eq $dir) { $dir = ''; break }
        $dir = $parent
    }
    if (-not $dir) {
        return 'the profile folder cannot be found'
    }
    $probe = Join-Path $dir ('.trama-write-probe-' + [guid]::NewGuid().ToString('N'))
    try {
        [System.IO.File]::WriteAllText($probe, '')
        Remove-Item -LiteralPath $probe -Force
    } catch {
        if (Test-Path -LiteralPath $probe) {
            try { Remove-Item -LiteralPath $probe -Force -ErrorAction SilentlyContinue } catch { }
        }
        return "the profile folder $dir is not writable ($($_.Exception.Message))"
    }
    return ''
}

function Get-CompletionBlockReason {
    param(
        [string]$ProfilePath,
        [hashtable]$PolicyResult,
        [bool]$ProfileExists,
        [bool]$ProfileDownloaded,
        [bool]$IsNetworkPath,
        [string]$WriteProblem
    )
    if ($IsNetworkPath) {
        return @{
            Reason = "the PowerShell profile is on a network path ($ProfilePath); PowerShell does not reliably load network profiles and may show warnings."
            Command = ''
            Effect = ''
        }
    }
    if (-not $PolicyResult.Allowed) {
        return @{
            Reason = [string]$PolicyResult.Reason
            Command = [string]$PolicyResult.Command
            Effect = [string]$PolicyResult.Effect
        }
    }
    if ($ProfileDownloaded -and ($PolicyResult.Policy -ieq 'RemoteSigned')) {
        $escaped = $ProfilePath.Replace("'", "''")
        return @{
            Reason = "the existing profile is marked as downloaded from the Internet and the policy is RemoteSigned ($ProfilePath)."
            Command = "Unblock-File -LiteralPath '$escaped'"
            Effect = 'removes the Mark-of-the-Web from that profile so RemoteSigned can load it; review the file before running it.'
        }
    }
    if ($WriteProblem) {
        return @{
            Reason = "the profile cannot be written: $WriteProblem. It may be read-only, lack permissions, or be protected by Controlled Folder Access."
            Command = ''
            Effect = ''
        }
    }
    return $null
}

function Format-CompletionBlockMessage {
    param(
        [string]$Reason,
        [string]$Command,
        [string]$Effect
    )
    $parts = @()
    $parts += "Tab completion cannot be enabled: $Reason"
    $parts += 'Nothing was installed or changed: the binary, PATH and profile are untouched.'
    if ($Command) {
        $parts += 'Run this command:'
        $parts += $Command
        if ($Effect) { $parts += "Effect: $Effect" }
    } else {
        $parts += 'No command changes this automatically.'
    }
    $parts += 'To continue, fix the condition and run the installer again, or install without tab completion by answering no (or set TRAMA_COMPLETION=no).'
    return ($parts -join "`n")
}

function Read-ProfileDocument([string]$Path) {
    if (-not (Test-Path -LiteralPath $Path -PathType Leaf)) {
        return @{
            Exists = $false
            Kind = 'utf8'
            Text = ''
            Bytes = [byte[]]@()
            NewLine = "`r`n"
        }
    }
    [byte[]]$bytes = [System.IO.File]::ReadAllBytes($Path)
    if ($null -eq $bytes) { $bytes = [byte[]]@() }
    $kind = 'utf8'
    $text = ''
    if ($bytes.Length -ge 3 -and $bytes[0] -eq 0xEF -and $bytes[1] -eq 0xBB -and $bytes[2] -eq 0xBF) {
        $kind = 'utf8bom'
        $text = [System.Text.Encoding]::UTF8.GetString($bytes, 3, $bytes.Length - 3)
    } elseif ($bytes.Length -ge 2 -and $bytes[0] -eq 0xFF -and $bytes[1] -eq 0xFE) {
        $kind = 'utf16le'
        $text = [System.Text.Encoding]::Unicode.GetString($bytes, 2, $bytes.Length - 2)
    } elseif ($bytes.Length -ge 2 -and $bytes[0] -eq 0xFE -and $bytes[1] -eq 0xFF) {
        $kind = 'utf16be'
        $text = [System.Text.Encoding]::BigEndianUnicode.GetString($bytes, 2, $bytes.Length - 2)
    } else {
        $strict = New-Object System.Text.UTF8Encoding($false, $true)
        try {
            $text = $strict.GetString($bytes)
            $kind = 'utf8'
        } catch {
            $text = [System.Text.Encoding]::GetEncoding(28591).GetString($bytes)
            $kind = 'latin1'
        }
    }
    $newLine = "`r`n"
    if ($text.Contains("`r`n")) {
        $newLine = "`r`n"
    } elseif ($text.Contains("`n")) {
        $newLine = "`n"
    } elseif ($text.Contains("`r")) {
        $newLine = "`r"
    }
    return @{
        Exists = $true
        Kind = $kind
        Text = $text
        Bytes = $bytes
        NewLine = $newLine
    }
}

function ConvertTo-ProfileBytes([hashtable]$Document, [string]$Text) {
    [byte[]]$out = [byte[]]@()
    switch ($Document.Kind) {
        'utf8bom' {
            $body = [System.Text.Encoding]::UTF8.GetBytes($Text)
            $out = New-Object byte[] ($body.Length + 3)
            $out[0] = 0xEF
            $out[1] = 0xBB
            $out[2] = 0xBF
            [Array]::Copy($body, 0, $out, 3, $body.Length)
        }
        'utf16le' {
            $body = [System.Text.Encoding]::Unicode.GetBytes($Text)
            $out = New-Object byte[] ($body.Length + 2)
            $out[0] = 0xFF
            $out[1] = 0xFE
            [Array]::Copy($body, 0, $out, 2, $body.Length)
        }
        'utf16be' {
            $body = [System.Text.Encoding]::BigEndianUnicode.GetBytes($Text)
            $out = New-Object byte[] ($body.Length + 2)
            $out[0] = 0xFE
            $out[1] = 0xFF
            [Array]::Copy($body, 0, $out, 2, $body.Length)
        }
        'latin1' {
            $out = [System.Text.Encoding]::GetEncoding(28591).GetBytes($Text)
        }
        default {
            $out = [System.Text.Encoding]::UTF8.GetBytes($Text)
        }
    }
    if ($null -eq $out) { $out = [byte[]]@() }
    return ,$out
}

function Split-ProfileLines([string]$Text) {
    $lines = New-Object System.Collections.ArrayList
    if (-not $Text) { return @() }
    $i = 0
    while ($i -lt $Text.Length) {
        $start = $i
        while ($i -lt $Text.Length -and $Text[$i] -ne "`r" -and $Text[$i] -ne "`n") { $i++ }
        $content = $Text.Substring($start, $i - $start)
        $eol = ''
        if ($i -lt $Text.Length) {
            if ($Text[$i] -eq "`r") {
                if (($i + 1) -lt $Text.Length -and $Text[$i + 1] -eq "`n") {
                    $eol = "`r`n"
                    $i += 2
                } else {
                    $eol = "`r"
                    $i++
                }
            } else {
                $eol = "`n"
                $i++
            }
        }
        [void]$lines.Add(@{ Content = $content; Eol = $eol })
    }
    return $lines.ToArray()
}

function Join-ProfileLines($Lines) {
    $builder = New-Object System.Text.StringBuilder
    foreach ($line in @($Lines)) {
        [void]$builder.Append([string]$line.Content)
        [void]$builder.Append([string]$line.Eol)
    }
    return $builder.ToString()
}

function Find-CompletionBlock($Lines) {
    $starts = @()
    $ends = @()
    $all = @($Lines)
    for ($i = 0; $i -lt $all.Count; $i++) {
        $trimmed = ([string]$all[$i].Content).Trim()
        if ($trimmed -eq $CompletionStartMarker) { $starts += $i }
        elseif ($trimmed -eq $CompletionEndMarker) { $ends += $i }
    }
    if ($starts.Count -eq 0 -and $ends.Count -eq 0) {
        return @{ State = 'none'; Start = -1; End = -1 }
    }
    if ($starts.Count -eq 1 -and $ends.Count -eq 1 -and $starts[0] -lt $ends[0]) {
        return @{ State = 'complete'; Start = $starts[0]; End = $ends[0] }
    }
    return @{ State = 'incomplete'; Start = -1; End = -1 }
}

function Get-ManualCompletionInfo {
    param(
        $Lines,
        [int]$Start = -1,
        [int]$End = -1
    )
    $all = @($Lines)
    $manualLine = $null
    $manualNumber = 0
    $pastedLine = $null
    $pastedNumber = 0
    for ($i = 0; $i -lt $all.Count; $i++) {
        if ($Start -ge 0 -and $i -ge $Start -and $i -le $End) { continue }
        $content = [string]$all[$i].Content
        $trimmed = $content.Trim()
        if (-not $trimmed) { continue }
        if ($trimmed.StartsWith('#')) { continue }
        if (-not $manualLine -and ($trimmed -match '(?i)(^|[^\w-])trama(\.exe)?\s+config\s+:completion\b')) {
            $manualLine = $trimmed
            $manualNumber = $i + 1
        }
        if (-not $pastedLine -and (($trimmed -match 'Register-ArgumentCompleter\s+-Native\s+-CommandName\s+trama') -or ($trimmed -match '_trama_complete'))) {
            $pastedLine = $trimmed
            $pastedNumber = $i + 1
        }
    }
    return @{
        ManualLine = $manualLine
        ManualNumber = $manualNumber
        PastedLine = $pastedLine
        PastedNumber = $pastedNumber
    }
}

function Get-PowerShellCompletionBlock([string]$BinaryPath, [string]$NewLine) {
    $escaped = $BinaryPath.Replace("'", "''")
    $blockLines = @(
        $CompletionStartMarker,
        "if (Test-Path -LiteralPath '$escaped' -PathType Leaf) {",
        "    & '$escaped' config :completion powershell | Out-String | Invoke-Expression",
        '}',
        $CompletionEndMarker
    )
    return (($blockLines -join $NewLine) + $NewLine)
}

function ConvertTo-BlockLines([string]$BlockText, [string]$NewLine) {
    $result = New-Object System.Collections.ArrayList
    $parts = [regex]::Split($BlockText, [regex]::Escape($NewLine))
    $last = $parts.Count - 1
    for ($i = 0; $i -lt $parts.Count; $i++) {
        if ($i -eq $last -and $parts[$i] -eq '') { continue }
        [void]$result.Add(@{ Content = $parts[$i]; Eol = $NewLine })
    }
    return $result.ToArray()
}

function Add-CompletionBlockToText {
    param(
        [string]$Text,
        [string]$BlockText,
        [string]$NewLine
    )
    $lines = @(Split-ProfileLines $Text)
    $block = Find-CompletionBlock $lines
    $manual = Get-ManualCompletionInfo -Lines $lines -Start $block.Start -End $block.End
    if ($manual.ManualLine) {
        return @{ Status = 'manual'; Text = $Text; Manual = $manual }
    }
    if ($block.State -eq 'incomplete') {
        return @{ Status = 'incomplete'; Text = $Text; Manual = $manual }
    }
    $blockLines = @(ConvertTo-BlockLines -BlockText $BlockText -NewLine $NewLine)
    $newLines = New-Object System.Collections.ArrayList
    if ($block.State -eq 'complete') {
        for ($i = 0; $i -lt $lines.Count; $i++) {
            if ($i -ge $block.Start -and $i -le $block.End) {
                if ($i -eq $block.Start) {
                    foreach ($line in $blockLines) { [void]$newLines.Add($line) }
                }
                continue
            }
            [void]$newLines.Add($lines[$i])
        }
        return @{ Status = 'replaced'; Text = (Join-ProfileLines $newLines); Manual = $manual }
    }
    if ($lines.Count -eq 0) {
        return @{ Status = 'added'; Text = $BlockText; Manual = $manual }
    }
    foreach ($line in $lines) { [void]$newLines.Add($line) }
    $last = $newLines[$newLines.Count - 1]
    if (-not $last.Eol) {
        $newLines[$newLines.Count - 1] = @{ Content = $last.Content; Eol = $NewLine }
    }
    foreach ($line in $blockLines) { [void]$newLines.Add($line) }
    return @{ Status = 'added'; Text = (Join-ProfileLines $newLines); Manual = $manual }
}

function Remove-CompletionBlockFromText([string]$Text) {
    $lines = @(Split-ProfileLines $Text)
    $block = Find-CompletionBlock $lines
    $manual = Get-ManualCompletionInfo -Lines $lines -Start $block.Start -End $block.End
    if ($block.State -eq 'none') {
        return @{ Status = 'none'; Text = $Text; Manual = $manual }
    }
    if ($block.State -eq 'incomplete') {
        return @{ Status = 'incomplete'; Text = $Text; Manual = $manual }
    }
    $newLines = New-Object System.Collections.ArrayList
    for ($i = 0; $i -lt $lines.Count; $i++) {
        if ($i -ge $block.Start -and $i -le $block.End) { continue }
        [void]$newLines.Add($lines[$i])
    }
    return @{ Status = 'removed'; Text = (Join-ProfileLines $newLines); Manual = $manual }
}

function Write-ProfileText {
    param(
        [string]$Path,
        [hashtable]$Document,
        [string]$NewText
    )
    [byte[]]$newBytes = ConvertTo-ProfileBytes -Document $Document -Text $NewText
    if ($null -eq $newBytes) { $newBytes = [byte[]]@() }
    [byte[]]$originalBytes = [byte[]]@()
    if ($Document.Exists) {
        if ($null -ne $Document.Bytes) {
            [byte[]]$originalBytes = $Document.Bytes
        }
        if ($null -eq $originalBytes) { $originalBytes = [byte[]]@() }
    }
    $backup = Join-Path ([System.IO.Path]::GetTempPath()) ('trama-profile-backup-' + [guid]::NewGuid().ToString('N') + '.tmp')
    if ($Document.Exists) {
        try {
            [System.IO.File]::WriteAllBytes($backup, $originalBytes)
        } catch {
            return @{ Ok = $false; Message = "could not create a temporary backup: $($_.Exception.Message)"; Backup = ''; Restored = $false }
        }
    }
    try {
        if (-not $Document.Exists) {
            $parent = Split-Path -Parent $Path
            if ($parent -and -not (Test-Path -LiteralPath $parent -PathType Container)) {
                [System.IO.Directory]::CreateDirectory($parent) | Out-Null
            }
        }
        [System.IO.File]::WriteAllBytes($Path, $newBytes)
    } catch {
        $message = $_.Exception.Message
        $restored = $false
        $restoreError = ''
        try {
            if ($Document.Exists) {
                [System.IO.File]::WriteAllBytes($Path, $originalBytes)
                $restored = $true
            } else {
                if (Test-Path -LiteralPath $Path) {
                    Remove-Item -LiteralPath $Path -Force -ErrorAction Stop
                }
                $restored = $true
            }
        } catch {
            $restoreError = $_.Exception.Message
        }
        $detail = "could not write the profile: $message"
        if ($Document.Exists) {
            if ($restored) {
                $detail = "$detail; the profile was restored from the backup kept at $backup"
            } else {
                $errorText = if ($restoreError) { $restoreError } else { 'unknown error' }
                $detail = "$detail; restoring the profile also failed ($errorText), so it was NOT restored; the original is kept at $backup"
            }
        } else {
            if ($restored) {
                $detail = "$detail; the partial new profile was removed"
            } else {
                $errorText = if ($restoreError) { $restoreError } else { 'unknown error' }
                $detail = "$detail; removing the partial new profile failed ($errorText)"
            }
        }
        return @{ Ok = $false; Message = $detail; Backup = $backup; Restored = $restored; OriginalExisted = [bool]$Document.Exists }
    }
    if (Test-Path -LiteralPath $backup) {
        try { Remove-Item -LiteralPath $backup -Force -ErrorAction SilentlyContinue } catch { }
    }
    return @{ Ok = $true; Message = ''; Backup = ''; Restored = $false }
}

function Resolve-CompletionAnswer {
    param([string]$Answer, [bool]$DefaultYes)
    $value = ''
    if ($null -ne $Answer) { $value = $Answer.Trim().ToLowerInvariant() }
    if ($value -eq '') { return @{ Valid = $true; Value = $DefaultYes } }
    switch ($value) {
        'y' { return @{ Valid = $true; Value = $true } }
        'yes' { return @{ Valid = $true; Value = $true } }
        's' { return @{ Valid = $true; Value = $true } }
        'si' { return @{ Valid = $true; Value = $true } }
        'n' { return @{ Valid = $true; Value = $false } }
        'no' { return @{ Valid = $true; Value = $false } }
        default { return @{ Valid = $false; Value = $false } }
    }
}

function Read-CompletionAnswer {
    param([string]$Prompt)
    return (Read-Host $Prompt)
}

function Test-CompletionInteractive {
    return ((-not [Console]::IsInputRedirected) -and (-not $env:CI) -and [Environment]::UserInteractive)
}

function Get-ManualLoadCommand {
    return 'trama config :completion powershell | Out-String | Invoke-Expression'
}

function Set-CompletionProfile {
    param(
        [hashtable]$Engine,
        [hashtable]$Info,
        [string]$Action
    )
    $path = [string]$Info.Profile
    $document = Read-ProfileDocument $path
    if ($Action -eq 'remove') {
        if (-not $document.Exists) { return }
        $result = Remove-CompletionBlockFromText -Text $document.Text
        if ($result.Status -eq 'incomplete') {
            Write-Host "Warning: $path has an incomplete Trama completion block (one marker is missing); the file was not modified. Fix or remove the marker manually."
            return
        }
        if ($result.Status -eq 'removed') {
            $write = Write-ProfileText -Path $path -Document $document -NewText $result.Text
            if ($write.Ok) {
                Write-Host "Removed the trama completion block from $path"
            } else {
                Write-Host "Warning: could not update $path ($($write.Message)). Remove the block between $CompletionStartMarker and $CompletionEndMarker manually."
            }
        }
        if ($result.Manual -and $result.Manual.ManualLine) {
            Write-Host "Warning: $path has a manual tab completion line that Trama did not add; remove it yourself: line $($result.Manual.ManualNumber): $($result.Manual.ManualLine)"
        }
        if ($result.Manual -and $result.Manual.PastedLine) {
            Write-Host "Warning: $path has a pasted completion script that Trama did not add; remove it yourself: line $($result.Manual.PastedNumber): $($result.Manual.PastedLine)"
        }
        return
    }
    $blockText = Get-PowerShellCompletionBlock -BinaryPath $Target -NewLine $document.NewLine
    $result = Add-CompletionBlockToText -Text $document.Text -BlockText $blockText -NewLine $document.NewLine
    if ($result.Manual -and $result.Manual.PastedLine) {
        Write-Host "Warning: $path contains a pasted completion script (line $($result.Manual.PastedNumber)); it may be outdated."
    }
    if ($result.Status -eq 'manual') {
        Write-Host "Warning: $path already has an active line for tab completion (line $($result.Manual.ManualNumber): $($result.Manual.ManualLine)); no Trama block was added."
        return
    }
    if ($result.Status -eq 'incomplete') {
        Write-Host "Warning: $path has an incomplete Trama completion block (one marker is missing); the file was not modified. Fix or remove the marker manually."
        return
    }
    $write = Write-ProfileText -Path $path -Document $document -NewText $result.Text
    if ($write.Ok) {
        if ($result.Status -eq 'replaced') {
            Write-Host "Updated the trama completion block in $path"
        } else {
            Write-Host "Enabled tab completion in $path"
        }
    } else {
        Write-Host "Warning: could not update $path ($($write.Message)). The binary is installed. Add this line to your profile manually: $(Get-ManualLoadCommand)"
    }
}

function Get-ProfileBlockState([string]$Path) {
    try {
        $document = Read-ProfileDocument $Path
        if (-not $document.Exists) { return 'none' }
        $lines = @(Split-ProfileLines $document.Text)
        return (Find-CompletionBlock $lines).State
    } catch {
        return 'none'
    }
}

function Join-PromptList([array]$Values) {
    if ($Values.Count -eq 0) { return '' }
    if ($Values.Count -eq 1) { return [string]$Values[0] }
    if ($Values.Count -eq 2) { return ([string]$Values[0] + ' and ' + [string]$Values[1]) }
    $head = @()
    for ($i = 0; $i -lt ($Values.Count - 1); $i++) { $head += [string]$Values[$i] }
    return (($head -join ', ') + ' and ' + [string]$Values[$Values.Count - 1])
}

function Invoke-CompletionSetup {
    param(
        [string]$Mode,
        [string]$VersionSupport,
        [array]$Engines
    )
    if ($VersionSupport -eq 'skip') { return @() }
    if ($VersionSupport -eq 'warn') {
        Write-Host 'Warning: Trama 1.5.0 and 1.5.1 have known Tab completion bugs; update to 1.5.2 or newer.'
    }
    if ($Engines.Count -eq 0) { return @() }
    $plans = @()
    $interactive = Test-CompletionInteractive
    $infos = @()
    foreach ($engine in $Engines) {
        $info = $null
        try {
            $info = Get-EngineInfo $engine
        } catch {
            $reason = "could not query $($engine.Name): $($_.Exception.Message)"
            if ($engine.Current -and $Mode -eq 'yes') {
                Fail (Format-CompletionBlockMessage -Reason $reason -Command '' -Effect '')
            }
            Write-Host "Warning: tab completion was not configured for $($engine.Name): $reason"
            continue
        }
        if (-not $info.Profile) {
            $reason = "could not determine the $($engine.Name) profile path"
            if ($engine.Current -and $Mode -eq 'yes') {
                Fail (Format-CompletionBlockMessage -Reason $reason -Command '' -Effect '')
            }
            Write-Host "Warning: tab completion was not configured for $($engine.Name): $reason"
            continue
        }
        $infos += @{ Engine = $engine; Info = $info }
    }
    if ($infos.Count -eq 0) { return @() }

    if ($Mode -eq 'no') {
        foreach ($entry in $infos) {
            $plans += @{ Engine = $entry.Engine; Info = $entry.Info; Action = 'remove' }
        }
        return $plans
    }

    $interactiveDecision = ''
    if ($Mode -eq 'ask' -and $interactive) {
        $currentEntry = $null
        foreach ($entry in $infos) {
            if ($entry.Engine.Current) { $currentEntry = $entry; break }
        }
        if (-not $currentEntry) {
            Write-Host 'Warning: tab completion was not configured because the current PowerShell engine could not be queried. Continuing without tab completion.'
            return @()
        }
        $names = @()
        $paths = @()
        foreach ($entry in $infos) {
            $names += [string]$entry.Engine.Name
            $paths += [string]$entry.Info.Profile
        }
        $blockState = Get-ProfileBlockState ([string]$currentEntry.Info.Profile)
        $defaultYes = ($blockState -eq 'complete')
        $defaultText = if ($defaultYes) { '[Y/n]' } else { '[y/N]' }
        $prompt = "Enable tab completion for $(Join-PromptList $names)? It adds a marked block to $(Join-PromptList $paths). $defaultText"
        $resolved = @{ Valid = $false; Value = $false }
        while (-not $resolved.Valid) {
            $raw = Read-CompletionAnswer -Prompt $prompt
            if ($null -eq $raw) {
                $resolved = @{ Valid = $true; Value = $defaultYes }
            } else {
                $resolved = Resolve-CompletionAnswer -Answer ([string]$raw) -DefaultYes $defaultYes
            }
            if (-not $resolved.Valid) {
                Write-Host 'Please answer y or n.'
            }
        }
        $interactiveDecision = if ($resolved.Value) { 'enable' } else { 'remove' }
    }

    foreach ($entry in $infos) {
        $engine = $entry.Engine
        $info = $entry.Info
        $path = [string]$info.Profile
        $action = ''
        if ($Mode -eq 'yes') {
            $action = 'enable'
        } elseif ($Mode -eq 'ask' -and $interactive) {
            $action = $interactiveDecision
        } else {
            $action = 'info'
        }
        if ($action -eq 'enable') {
            $policy = Test-CompletionPolicy -MachinePolicy $info.MachinePolicy -UserPolicy $info.UserPolicy -CurrentUser $info.CurrentUser -LocalMachine $info.LocalMachine -DefaultPolicy $info.Effective -LanguageMode $info.LanguageMode
            $profileExists = Test-Path -LiteralPath $path -PathType Leaf
            $isNetwork = Test-NetworkPath $path
            $downloaded = $false
            if ($profileExists) { $downloaded = Test-ProfileDownloaded $path }
            $writeProblem = ''
            if ((-not $isNetwork) -and $policy.Allowed -and (-not ($downloaded -and ($policy.Policy -ieq 'RemoteSigned')))) {
                $writeProblem = Get-ProfileWriteProblem $path
            }
            $blocked = Get-CompletionBlockReason -ProfilePath $path -PolicyResult $policy -ProfileExists $profileExists -ProfileDownloaded $downloaded -IsNetworkPath $isNetwork -WriteProblem $writeProblem
            if ($blocked) {
                $message = Format-CompletionBlockMessage -Reason $blocked.Reason -Command $blocked.Command -Effect $blocked.Effect
                if ($engine.Current) {
                    Fail $message
                }
                Write-Host "Warning: tab completion was not configured for $($engine.Name): $message"
                $action = 'blocked-other'
            }
        }
        $plans += @{ Engine = $engine; Info = $info; Action = $action }
    }
    return $plans
}

function Invoke-TramaInstall {
    param([switch]$Uninstall)
    try {
        if ($Uninstall) {
            if (Test-Path -LiteralPath $Target) {
                Remove-Item -LiteralPath $Target -Force
                Write-Host "Removed $Target"
            } else {
                Write-Host "Nothing to remove at $Target"
            }
            if (-not $CustomDir) {
                if (Test-Path -LiteralPath $DefaultDir) {
                    $left = @(Get-ChildItem -LiteralPath $DefaultDir -Force)
                    if ($left.Count -eq 0) {
                        Remove-Item -LiteralPath $DefaultDir -Force -ErrorAction SilentlyContinue
                    }
                }
                Remove-UserPathEntry $DefaultDir | Out-Null
            } else {
                Remove-SessionPathEntry $InstallDir
            }
            try {
                $engines = @(Get-TargetEngines)
                foreach ($engine in $engines) {
                    try {
                        $info = Get-EngineInfo $engine
                    } catch {
                        continue
                    }
                    if ($info.Profile) {
                        Set-CompletionProfile -Engine $engine -Info $info -Action 'remove'
                    }
                }
            } catch {
                Write-Host "Warning: could not check shell profiles for the Trama completion block: $($_.Exception.Message)"
            }
            return
        }

        $selection = Resolve-TramaSelection
        if ($selection.Announcement) {
            Write-Host $selection.Announcement
        }

        $arch = $env:PROCESSOR_ARCHITECTURE
        if ($env:PROCESSOR_ARCHITEW6432) { $arch = $env:PROCESSOR_ARCHITEW6432 }
        switch ($arch.ToUpperInvariant()) {
            'AMD64' { $goArch = 'amd64' }
            'ARM64' { $goArch = 'arm64' }
            default { Fail "unsupported architecture: $arch" }
        }

        if ($DownloadBase) {
            if ($DownloadBase -match '^https://') {
                # allowed
            } elseif (Test-Path -LiteralPath $DownloadBase -PathType Container) {
                # local test/mirror folder
            } else {
                Fail 'TRAMA_DOWNLOAD_BASE must be an https URL or a local folder'
            }
        }

        $completionMode = Get-CompletionMode
        $versionSupport = $selection.VersionSupport
        $plans = @()
        if ($versionSupport -ne 'skip') {
            $engines = @(Get-TargetEngines)
            $plans = @(Invoke-CompletionSetup -Mode $completionMode -VersionSupport $versionSupport -Engines $engines)
        }

        $Base = Get-TramaDownloadBaseUrl -Selection $selection

        $Name = "trama-windows-$goArch.exe"
        $Tmp = Join-Path ([System.IO.Path]::GetTempPath()) ("trama-install-" + [guid]::NewGuid().ToString('N'))
        New-Item -ItemType Directory -Path $Tmp | Out-Null

        try {
            $BinaryPath = Join-Path $Tmp $Name
            $SumsPath = Join-Path $Tmp 'SHA256SUMS'
            Write-Host "Downloading $Name"
            $downloadUrl = "$Base/$Name"
            try {
                Get-Download $Base $Name $BinaryPath
                $downloadUrl = "$Base/SHA256SUMS"
                Get-Download $Base 'SHA256SUMS' $SumsPath
            } catch {
                Fail "could not download Trama $($selection.Version) from ${downloadUrl}: $($_.Exception.Message); nothing was installed or changed."
            }

            $line = Get-Content -LiteralPath $SumsPath | Where-Object { $_ -match ("^[0-9a-fA-F]{64}\s+\*?" + [regex]::Escape($Name) + '$') } | Select-Object -First 1
            if (-not $line) { Fail "SHA256SUMS has no entry for $Name" }
            $expected = ($line -split '\s+')[0].ToLowerInvariant()
            try {
                $actual = Get-Sha256Hex -Path $BinaryPath
            } catch {
                Fail "could not compute SHA-256 for ${Name}: $($_.Exception.Message)"
            }
            if (-not $actual) {
                Fail "could not compute SHA-256 for ${Name}: empty digest"
            }
            if ($actual -ne $expected) {
                Remove-Item -LiteralPath $BinaryPath -Force -ErrorAction SilentlyContinue
                Fail "checksum mismatch for $Name (expected $expected, got $actual)"
            }

            New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
            Copy-Item -LiteralPath $BinaryPath -Destination $Target -Force
            Write-Host "Installed $Target"

            if (-not $CustomDir) {
                if (Add-UserPathEntry $DefaultDir) {
                    Write-Host 'Added the install folder to the user PATH. Open a new terminal.'
                }
            } else {
                Add-SessionPathEntry $InstallDir
                $userPath = Get-UserPath
                if (-not (Test-UserPathEntry $userPath $InstallDir)) {
                    Write-Host "Add $InstallDir to your user PATH by running this PowerShell 5.1 command (it is not executed):"
                    Write-Host (Get-UserPathAddCommand -Directory $InstallDir)
                    Write-Host 'Open a new terminal after running it.'
                }
            }

            $other = Get-Command trama -All -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
            if ($other -and ($other.Source -ine $Target)) {
                Write-Host "Warning: another trama is earlier in PATH: $($other.Source). Remove it or reorder PATH so $Target wins."
            }

            $git = Get-Command git -ErrorAction SilentlyContinue
            if (-not $git) {
                Write-Host 'Warning: git was not found; Trama needs git 2.30 or newer.'
            } else {
                $raw = (& git --version) 2>$null
                if ($raw -match '(\d+)\.(\d+)') {
                    $major = [int]$Matches[1]
                    $minor = [int]$Matches[2]
                    if (($major -lt 2) -or (($major -eq 2) -and ($minor -lt 30))) {
                        Write-Host "Warning: git $($Matches[0]) is older than 2.30."
                    }
                }
            }
        } finally {
            Remove-Item -LiteralPath $Tmp -Recurse -Force -ErrorAction SilentlyContinue
        }

        foreach ($plan in $plans) {
            if ($plan.Action -eq 'enable' -or $plan.Action -eq 'remove') {
                Set-CompletionProfile -Engine $plan.Engine -Info $plan.Info -Action $plan.Action
            } elseif ($plan.Action -eq 'info') {
                $path = [string]$plan.Info.Profile
                $command = Get-ManualLoadCommand
                Write-Host "Tab completion was not changed for $($plan.Engine.Name) (no terminal or CI)."
                Write-Host "To load it in the current session, run: $command"
                Write-Host "To enable it with the installer, run it again with TRAMA_COMPLETION=yes, or add that line to $path."
            }
        }
    } catch {
        Write-Host "trama install: $($_.Exception.Message)" -ForegroundColor Red
        if ($ScriptPath) {
            exit 1
        }
    }
}

if (-not $env:TRAMA_TEST_LOAD_ONLY) {
    Invoke-TramaInstall -Uninstall:$Uninstall
}
