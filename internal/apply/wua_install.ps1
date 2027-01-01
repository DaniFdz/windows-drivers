param([Parameter(Mandatory = $true)][string]$UpdateId)
# Finds one pending Windows Update driver by UpdateID, downloads it and installs
# it. Prints a single JSON object describing the outcome.
$ProgressPreference = 'SilentlyContinue'
$ErrorActionPreference = 'Stop'
try { [Console]::OutputEncoding = New-Object System.Text.UTF8Encoding($false) } catch {}

$out = [ordered]@{
  ok            = $false
  stage         = 'search'
  resultCode    = -1
  hresult       = ''
  rebootRequired = $false
  message       = ''
  updateTitle   = ''
  alreadyInstalled = $false
}
function Hex([object]$hr) {
  try { return ('0x{0:X8}' -f ([uint32]$hr -band 0xFFFFFFFF)) } catch { return '' }
}

try {
  $session = New-Object -ComObject Microsoft.Update.Session
  $searcher = $session.CreateUpdateSearcher()
  try { $searcher.ClientApplicationID = 'windows-drivers' } catch {}
  $result = $searcher.Search("IsInstalled=0 and Type='Driver' and IsHidden=0")

  $update = $null
  foreach ($u in $result.Updates) {
    if ([string]$u.Identity.UpdateID -eq $UpdateId) { $update = $u; break }
  }
  if ($null -eq $update) {
    $out.message = 'The update is no longer offered by Windows Update. It may already be installed or hidden.'
    $out.stage = 'not-found'
    $out | ConvertTo-Json -Compress
    exit 0
  }
  $out.updateTitle = [string]$update.Title

  if (-not $update.EulaAccepted) { try { [void]$update.AcceptEula() } catch {} }

  if (-not $update.IsDownloaded) {
    $out.stage = 'download'
    $coll = New-Object Microsoft.Update.UpdateColl
    [void]$coll.Add($update)
    $dl = $session.CreateUpdateDownloader()
    $dl.Updates = $coll
    $r = $dl.Download()
    $out.resultCode = [int]$r.ResultCode
    $out.hresult = (Hex $r.HResult)
    if (($r.ResultCode -ne 2) -and ($r.ResultCode -ne 3)) {
      $out.message = "Download failed (result code $($r.ResultCode), HRESULT $($out.hresult))."
      $out | ConvertTo-Json -Compress
      exit 0
    }
  }

  $out.stage = 'install'
  $coll2 = New-Object Microsoft.Update.UpdateColl
  [void]$coll2.Add($update)
  $inst = $session.CreateUpdateInstaller()
  $inst.Updates = $coll2
  $ir = $inst.Install()
  $out.resultCode = [int]$ir.ResultCode
  $out.hresult = (Hex $ir.HResult)
  try { $out.rebootRequired = [bool]$inst.RebootRequired } catch { $out.rebootRequired = $false }

  if (($ir.ResultCode -eq 2) -or ($ir.ResultCode -eq 3)) {
    $out.ok = $true
    $out.stage = 'done'
    if ($ir.ResultCode -eq 2) { $out.message = 'Driver update installed.' }
    else { $out.message = 'Driver update installed with warnings (result code 3).' }
  } else {
    $out.message = "Install failed (result code $($ir.ResultCode), HRESULT $($out.hresult))."
  }
} catch {
  $out.message = [string]$_.Exception.Message
  if ($out.stage -eq 'install') { $out.stage = 'install-failed' }
}
$out | ConvertTo-Json -Compress
