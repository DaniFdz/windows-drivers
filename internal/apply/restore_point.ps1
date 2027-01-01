# Creates a System Restore checkpoint before driver changes and reports whether
# one exists from the last 24 hours.
$ProgressPreference = 'SilentlyContinue'
$ErrorActionPreference = 'Stop'
try { [Console]::OutputEncoding = New-Object System.Text.UTF8Encoding($false) } catch {}

$out = [ordered]@{
  ok            = $false
  created       = $false
  recentExists  = $false
  latestTime    = ''
  latestAgeHours = -1
  message       = ''
}

# Get-ComputerRestorePoint returns CreationTime as a DMTF string such as
# "20261226160824.882980-000" (or, depending on the provider, a DateTime).
function Convert-RPTime([object]$v) {
  if ($null -eq $v) { return $null }
  if ($v -is [datetime]) { return $v }
  $s = [string]$v
  try { return [System.Management.ManagementDateTimeConverter]::ToDateTime($s) } catch {}
  try { return [datetime]::Parse($s) } catch {}
  return $null
}

function Get-RPLatest([object[]]$points) {
  $max = 0
  $latest = $null
  foreach ($rp in $points) {
    $seq = 0
    try { $seq = [int]$rp.SequenceNumber } catch {}
    if ($seq -gt $max) {
      $max = $seq
      $latest = Convert-RPTime $rp.CreationTime
    }
  }
  return @{ Seq = $max; Time = $latest }
}

try {
  $before = @(Get-ComputerRestorePoint -ErrorAction SilentlyContinue)
  $b = Get-RPLatest $before
  if ($null -ne $b.Time) {
    $out.latestTime = $b.Time.ToString('yyyy-MM-dd HH:mm:ss')
    $out.latestAgeHours = [math]::Round(((Get-Date) - $b.Time).TotalHours, 1)
    if ($out.latestAgeHours -ge -0.1 -and $out.latestAgeHours -le 24) { $out.recentExists = $true }
  }

  if (-not $out.recentExists) {
    try {
      Checkpoint-Computer -Description 'windows-drivers: before driver updates' -RestorePointType 'DEVICE_DRIVER_INSTALL' -ErrorAction Stop
      Start-Sleep -Milliseconds 500
    } catch {
      $out.message = [string]$_.Exception.Message
    }
    $after = @(Get-ComputerRestorePoint -ErrorAction SilentlyContinue)
    $a = Get-RPLatest $after
    if ($a.Seq -gt $b.Seq) {
      $out.created = $true
      $out.recentExists = $true
      if ($null -ne $a.Time) { $out.latestTime = $a.Time.ToString('yyyy-MM-dd HH:mm:ss') }
      $out.latestAgeHours = 0
      $out.message = 'Restore point created.'
    } elseif ($out.message -eq '') {
      $out.message = 'Windows did not create a new restore point (System Restore limits checkpoints to one per 24 hours, or System Protection is turned off for the system drive).'
    }
  } else {
    $out.message = 'A restore point from the last 24 hours already exists.'
  }
  $out.ok = $true
} catch {
  $out.message = [string]$_.Exception.Message
}
$out | ConvertTo-Json -Compress
