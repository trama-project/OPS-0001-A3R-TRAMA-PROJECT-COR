Register-ArgumentCompleter -Native -CommandName trama -ScriptBlock {
    param($wordToComplete, $commandAst, $cursorPosition)
    $words = @()
    $elements = @($commandAst.CommandElements)
    for ($i = 1; $i -lt $elements.Count; $i++) {
        $words += $elements[$i].Extent.Text
    }
    $text = $commandAst.ToString()
    if ($cursorPosition -gt $text.Length) { $cursorPosition = $text.Length }
    if ($text.Length -eq 0 -or $text[$cursorPosition - 1] -eq ' ') {
        if ($wordToComplete -eq '') { $words += '' }
    } elseif ($words.Count -eq 0 -or $words[-1] -ne $wordToComplete) {
        $words += $wordToComplete
    }
    $lines = @(& trama __complete @words 2>$null)
    if ($lines.Count -lt 1) { return }
    $directive = $lines[$lines.Count - 1]
    if ($directive -eq ':files' -or $directive -eq ':dirs' -or $directive -eq ':none') {
        # Native filesystem completion completes paths in PowerShell; :none means no suggestions.
        return
    }
    for ($i = 0; $i -lt $lines.Count - 1; $i++) {
        $line = [string]$lines[$i]
        if ($line -eq $directive -or $line -eq '') { continue }
        $parts = $line -split "`t", 2
        $value = $parts[0]
        $description = ''
        if ($parts.Count -gt 1) { $description = $parts[1] }
        [System.Management.Automation.CompletionResult]::new($value, $value, 'ParameterValue', $description)
    }
}
