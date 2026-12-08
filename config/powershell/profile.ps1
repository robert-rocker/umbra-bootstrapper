# Umbra PowerShell 7 profile block (ADR 0050: native Windows PowerShell)
# Inserted inside marked `# >>> umbra >>>` / `# <<< umbra <<<` guards in $PROFILE.

if (Get-Command mise -ErrorAction SilentlyContinue) {
    (& mise activate pwsh) | Out-String | Invoke-Expression
}

if (Get-Command starship -ErrorAction SilentlyContinue) {
    (& starship init powershell) | Out-String | Invoke-Expression
}

if (Get-Command zoxide -ErrorAction SilentlyContinue) {
    (& zoxide init powershell) | Out-String | Invoke-Expression
}
