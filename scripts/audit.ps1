$failures = @()
if (Select-String -Path (Get-ChildItem -Recurse -Include *.go).FullName -Pattern 'fmt\.Println|log\.Print\b(?!f)' -Quiet) {
    $failures += 'Use structured request logging instead of debug prints'
}
if (Select-String -Path README.md -Pattern 'go run ./cmd/api' -Quiet) { } else {
    $failures += 'README missing the run command'
}
if (Test-Path openapi.yaml) { } else { $failures += 'OpenAPI document missing' }
if ($failures.Count -eq 0) {
    Write-Host 'security audit passed'
    exit 0
}
$failures | ForEach-Object { Write-Error $_ }
exit 1
