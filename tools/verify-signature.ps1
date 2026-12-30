# verify-signature.ps1 — بررسی امضای Authenticode و تطابق آن با گواهی پین‌شده
#
# استفاده:
#   ./tools/verify-signature.ps1 -Path dist/VISTORA-Setup-win64-v3.1.1.exe
#
# اگر docs/CERTIFICATE-THUMBPRINT.txt فقط کامنت داشته باشد، بررسی پین
# رد می‌شود (بیلد بدون امضا). اگر اثر انگشت باشد، امضا باید معتبر و دقیقاً
# از همان گواهی باشد؛ وگرنه اسکریپت با خطا خارج می‌شود.
#
# این اسکریپت هیچ کلید خصوصی نمی‌خواهد؛ فقط گواهی عمومی/اثر انگشت را می‌خواند.
param(
    [Parameter(Mandatory = $true)][string]$Path,
    [string]$ThumbprintFile = "docs/CERTIFICATE-THUMBPRINT.txt"
)

$ErrorActionPreference = "Stop"

if (-not (Test-Path -LiteralPath $Path)) {
    throw "File not found: $Path"
}

$pinned = $null
if (Test-Path -LiteralPath $ThumbprintFile) {
    $line = Get-Content -LiteralPath $ThumbprintFile |
        Where-Object { $_ -match '\S' -and $_ -notmatch '^\s*#' } |
        Select-Object -First 1
    if ($line) {
        $pinned = ($line -replace '\s', '').ToUpperInvariant()
    }
}

if (-not $pinned) {
    Write-Host "No pinned thumbprint in $ThumbprintFile — skipping certificate pin check."
    exit 0
}

$signature = Get-AuthenticodeSignature -FilePath $Path
if ($signature.Status -ne 'Valid') {
    throw "Authenticode status for $Path is '$($signature.Status)' (expected 'Valid')."
}
if (-not $signature.SignerCertificate) {
    throw "No signer certificate returned for $Path."
}

$actual = $signature.SignerCertificate.Thumbprint.ToUpperInvariant()
if ($actual -ne $pinned) {
    throw "Signer thumbprint mismatch for $Path.`n  expected: $pinned`n  actual:   $actual"
}

Write-Host "PASS Authenticode signature matches pinned certificate ($pinned)"
