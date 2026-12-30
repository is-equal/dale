# Installs the latest release of dale on Windows, for the current user.
# A block of its own, so that the settings do not stay in the session after "irm ... | iex".
& {
  $ErrorActionPreference = 'Stop'
  # The progress bar makes the download of PowerShell 5.1 many times slower.
  $ProgressPreference = 'SilentlyContinue'
  [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

  $releases = 'https://github.com/is-equal/dale/releases/latest/download'
  $folder = Join-Path $env:LOCALAPPDATA 'Programs\dale'
  $program = Join-Path $folder 'dale.exe'

  # The variable of the process gives the emulated processor, and the registry gives the real one.
  $processor = (Get-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Environment').PROCESSOR_ARCHITECTURE
  $name = switch ($processor) {
    'ARM64' { 'dale_windows_arm64.zip' }
    'AMD64' { 'dale_windows_amd64.zip' }
    default { throw "dale: there is no program for the processor $processor" }
  }

  # The same disk as the final place, so the last move is one step and never leaves half a program.
  $temporary = Join-Path $folder "new-$PID"
  $package = Join-Path $temporary $name
  $sums = Join-Path $temporary 'SHA256SUMS'
  $new = Join-Path $temporary 'dale.exe'
  New-Item -ItemType Directory -Force $temporary | Out-Null
  try {
    Write-Host "Downloading $name"
    Invoke-WebRequest -UseBasicParsing "$releases/$name" -OutFile $package
    Invoke-WebRequest -UseBasicParsing "$releases/SHA256SUMS" -OutFile $sums

    $line = Get-Content $sums | Where-Object { ($_ -split '\s+')[1] -eq $name }
    if (-not $line) { throw "dale: SHA256SUMS does not have $name" }
    if ((Get-FileHash $package -Algorithm SHA256).Hash -ne ($line -split '\s+')[0]) {
      throw "dale: the SHA-256 of $name is not the one of the release, so nothing was installed"
    }

    # Expand-Archive is a script, and Windows can refuse scripts.
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    [IO.Compression.ZipFile]::ExtractToDirectory($package, $temporary)
    $version = & $new --version
    if ($LASTEXITCODE -ne 0) { throw "dale: $name does not run on this computer, so nothing was installed" }
    try { Move-Item -Force $new $program } catch { throw "dale: could not replace $program. Close each dale that runs, and try again. $_" }
    Write-Host "Installed $version in $program"
  } finally {
    Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $temporary
  }

  # [Environment]::GetEnvironmentVariable replaces each %NAME% of the PATH by its value, so read the registry.
  $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
  $path = [string]$key.GetValue('Path', '', 'DoNotExpandEnvironmentNames')
  if (($path -split ';') -notcontains $folder) {
    $key.SetValue('Path', (@($path.TrimEnd(';'), $folder) -ne '' -join ';'), 'ExpandString')
    # This changes no variable. It tells Windows to read the registry again, so that a new terminal finds dale.
    [Environment]::SetEnvironmentVariable('DALE_INSTALL', $null, 'User')
    Write-Host 'Open a new terminal to call it as dale.'
  }
  $key.Close()

  # A new terminal has the folders of the computer before the ones of the user. File.Exists gives no error for a disk that is gone.
  $paths = [Environment]::GetEnvironmentVariable('Path', 'Machine') + ';' + [Environment]::GetEnvironmentVariable('Path', 'User')
  # A folder in quotes can have a semicolon. The rule is the one of dale, in internal/system/path_list.go.
  $first = [regex]::Matches($paths, '"[^"]*"(?=[;\\/]|$)[^;]*|[^;]+') | ForEach-Object { $_.Value.Replace('"', '').TrimEnd('\') + '\dale.exe' } |
    Where-Object { [IO.File]::Exists($_) } | Select-Object -First 1
  if ($first -and $first -ne $program) {
    Write-Host "Another dale comes first in your PATH: $first"
    Write-Host "To call this one as dale, delete the other, or put $folder before its folder in the PATH."
  }
}
