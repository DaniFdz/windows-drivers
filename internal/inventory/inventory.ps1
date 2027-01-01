# windows-drivers inventory script.
# Prints one JSON object describing the machine, its signed drivers and the
# driver updates Windows Update is offering. Every section is guarded so a
# failure in one class never loses the rest.
$ProgressPreference = 'SilentlyContinue'
$ErrorActionPreference = 'Continue'
try { [Console]::OutputEncoding = New-Object System.Text.UTF8Encoding($false) } catch {}

function Iso([object]$d) {
  if ($null -eq $d) { return $null }
  try { return ([datetime]$d).ToString('yyyy-MM-dd') } catch { return $null }
}
function ToInt([object]$v) {
  if ($null -eq $v) { return 0 }
  try { return [int]$v } catch { return 0 }
}
function ToInt64([object]$v) {
  if ($null -eq $v) { return [int64]0 }
  try { return [int64]$v } catch { return [int64]0 }
}

$os = $null; try { $os = Get-CimInstance Win32_OperatingSystem -ErrorAction Stop } catch {}
$cv = $null; try { $cv = Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion' -ErrorAction SilentlyContinue } catch {}
$cs = $null; try { $cs = Get-CimInstance Win32_ComputerSystem -ErrorAction SilentlyContinue } catch {}
$cpu = $null; try { $cpu = Get-CimInstance Win32_Processor -ErrorAction SilentlyContinue | Select-Object -First 1 } catch {}
$bb = $null; try { $bb = Get-CimInstance Win32_BaseBoard -ErrorAction SilentlyContinue | Select-Object -First 1 } catch {}
$bios = $null; try { $bios = Get-CimInstance Win32_BIOS -ErrorAction SilentlyContinue | Select-Object -First 1 } catch {}
$mem = @(); try { $mem = @(Get-CimInstance Win32_PhysicalMemory -ErrorAction SilentlyContinue) } catch {}
$gpu = @(); try { $gpu = @(Get-CimInstance Win32_VideoController -ErrorAction SilentlyContinue) } catch {}
$disk = @(); try { $disk = @(Get-CimInstance Win32_DiskDrive -ErrorAction SilentlyContinue) } catch {}

$signed = @()
try {
  $signed = @(Get-CimInstance Win32_PnPSignedDriver -ErrorAction SilentlyContinue | ForEach-Object {
    [ordered]@{
      DeviceName    = [string]$_.DeviceName
      DeviceClass   = [string]$_.DeviceClass
      DeviceID      = [string]$_.DeviceID
      DriverVersion = [string]$_.DriverVersion
      DriverDate    = (Iso $_.DriverDate)
      Provider      = [string]$_.DriverProviderName
      InfName       = [string]$_.InfName
      IsSigned      = [bool]$_.IsSigned
      Signer        = [string]$_.Signer
    }
  })
} catch {}

$wu = [ordered]@{ Count = 0; ResultCode = 0; Updates = @(); Error = $null }
try {
  $session = New-Object -ComObject Microsoft.Update.Session
  $searcher = $session.CreateUpdateSearcher()
  try { $searcher.ClientApplicationID = 'windows-drivers' } catch {}
  $result = $searcher.Search("IsInstalled=0 and Type='Driver' and IsHidden=0")
  $ups = @()
  foreach ($u in $result.Updates) {
    $ups += [ordered]@{
      UpdateID            = [string]$u.Identity.UpdateID
      Title               = [string]$u.Title
      DriverClass         = [string]$u.DriverClass
      DriverManufacturer  = [string]$u.DriverManufacturer
      DriverModel         = [string]$u.DriverModel
      DriverProvider      = [string]$u.DriverProvider
      DriverVerDate       = (Iso $u.DriverVerDate)
      DriverHardwareID    = [string]$u.DriverHardwareID
      MaxDownloadSize     = (ToInt64 $u.MaxDownloadSize)
      MinDownloadSize     = (ToInt64 $u.MinDownloadSize)
      IsDownloaded        = [bool]$u.IsDownloaded
      RebootRequired      = [bool]$u.RebootRequired
      Description         = [string]$u.Description
    }
  }
  $wu.Count = $ups.Count
  $wu.ResultCode = (ToInt $result.ResultCode)
  $wu.Updates = $ups
} catch {
  $wu.Error = [string]$_.Exception.Message
}

$out = [ordered]@{
  Os = [ordered]@{
    Caption        = if ($os) { [string]$os.Caption } else { '' }
    Version        = if ($os) { [string]$os.Version } else { '' }
    Build          = if ($os) { [string]$os.BuildNumber } else { '' }
    Arch           = if ($os) { [string]$os.OSArchitecture } else { '' }
    DisplayVersion = if ($cv) { [string]$cv.DisplayVersion } else { '' }
    ProductName    = if ($cv) { [string]$cv.ProductName } else { '' }
    UBR            = if ($cv) { (ToInt $cv.UBR) } else { 0 }
  }
  Computer = [ordered]@{
    Name                = if ($cs) { [string]$cs.Name } else { '' }
    Manufacturer        = if ($cs) { [string]$cs.Manufacturer } else { '' }
    Model               = if ($cs) { [string]$cs.Model } else { '' }
    TotalPhysicalMemory = if ($cs) { (ToInt64 $cs.TotalPhysicalMemory) } else { [int64]0 }
  }
  Cpu = [ordered]@{
    Name        = if ($cpu) { ([string]$cpu.Name).Trim() } else { '' }
    Manufacturer = if ($cpu) { [string]$cpu.Manufacturer } else { '' }
    Cores       = if ($cpu) { (ToInt $cpu.NumberOfCores) } else { 0 }
    Logical     = if ($cpu) { (ToInt $cpu.NumberOfLogicalProcessors) } else { 0 }
  }
  Board = [ordered]@{
    Manufacturer = if ($bb) { [string]$bb.Manufacturer } else { '' }
    Product      = if ($bb) { [string]$bb.Product } else { '' }
    Version      = if ($bb) { [string]$bb.Version } else { '' }
  }
  Bios = [ordered]@{
    Manufacturer = if ($bios) { [string]$bios.Manufacturer } else { '' }
    Version      = if ($bios) { [string]$bios.SMBIOSBIOSVersion } else { '' }
    ReleaseDate  = if ($bios) { (Iso $bios.ReleaseDate) } else { $null }
  }
  Memory = @($mem | ForEach-Object {
    [ordered]@{
      Capacity     = (ToInt64 $_.Capacity)
      Speed        = (ToInt $_.Speed)
      Manufacturer = [string]$_.Manufacturer
      PartNumber   = ([string]$_.PartNumber).Trim()
      Slot         = [string]$_.DeviceLocator
      Type         = (ToInt $_.SMBIOSMemoryType)
    }
  })
  Gpus = @($gpu | ForEach-Object {
    [ordered]@{
      Name          = [string]$_.Name
      DriverVersion = [string]$_.DriverVersion
      DriverDate    = (Iso $_.DriverDate)
      PnpId         = [string]$_.PNPDeviceID
      Vendor        = [string]$_.AdapterCompatibility
      Ram           = (ToInt64 $_.AdapterRAM)
    }
  })
  Disks = @($disk | ForEach-Object {
    [ordered]@{
      Model     = [string]$_.Model
      Size      = (ToInt64 $_.Size)
      Interface = [string]$_.InterfaceType
      Media     = [string]$_.MediaType
      PnpId     = [string]$_.PNPDeviceID
    }
  })
  SignedDrivers = $signed
  WU = $wu
}
$out | ConvertTo-Json -Depth 6 -Compress
