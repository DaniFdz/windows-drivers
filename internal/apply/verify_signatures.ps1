param([Parameter(Mandatory = $true)][string]$Directory)
# Verifies the Authenticode signatures of every catalog (.cat) file in an
# extracted driver package. Prints JSON: {ok, message, files:[{name,status,signer}]}.
$ProgressPreference = 'SilentlyContinue'
try { [Console]::OutputEncoding = New-Object System.Text.UTF8Encoding($false) } catch {}

$out = [ordered]@{ ok = $false; message = ''; files = @() }
try {
  $cats = @(Get-ChildItem -LiteralPath $Directory -Recurse -Filter *.cat -File -ErrorAction SilentlyContinue)
  if ($cats.Count -eq 0) {
    $out.message = 'The driver package does not contain a signed catalog (.cat) file.'
    $out | ConvertTo-Json -Compress
    exit 0
  }
  $list = @()
  $allValid = $true
  foreach ($c in $cats) {
    $sig = $null
    try { $sig = Get-AuthenticodeSignature -LiteralPath $c.FullName } catch {}
    $status = 'Unknown'
    $signer = ''
    if ($sig -ne $null) {
      $status = [string]$sig.Status
      if ($sig.SignerCertificate -ne $null) { $signer = [string]$sig.SignerCertificate.Subject }
    }
    if ($status -ne 'Valid') { $allValid = $false }
    $list += [ordered]@{ name = $c.Name; status = $status; signer = $signer }
  }
  $out.files = $list
  $out.ok = $allValid
  if ($allValid) { $out.message = 'Driver package signature verified.' }
  else { $out.message = 'The driver package signature could not be verified.' }
} catch {
  $out.message = [string]$_.Exception.Message
}
$out | ConvertTo-Json -Depth 5 -Compress
