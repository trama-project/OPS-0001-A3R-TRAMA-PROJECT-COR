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
    # Windows PowerShell 5.1 and the Legacy native passing mode drop empty
    # arguments; a literal "" keeps the empty current word intact.
    $emptyArgument = '""'
    if ($PSVersionTable.PSVersion -ge [version]'7.3' -and $PSNativeCommandArgumentPassing -ne 'Legacy') {
        $emptyArgument = ''
    }
    $callWords = @()
    foreach ($word in $words) {
        if ($word -eq '') {
            $callWords += $emptyArgument
        } else {
            $callWords += $word
        }
    }
    $lines = @(& trama __complete @callWords 2>$null)
    if ($lines.Count -lt 1) { return }
    $directive = $lines[$lines.Count - 1]
    if ($directive -eq ':files' -or $directive -eq ':dirs') {
        # Native filesystem completion completes paths in PowerShell. :none
        # means no path delegation; it does not hide the suggestion lines.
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
