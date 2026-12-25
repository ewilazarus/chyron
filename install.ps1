# Installs or updates Chyron on Windows. $env:CHYRON_VERSION = 'v1.2.3' picks a release; the default is the latest.
& {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue' # the progress bar makes downloads very slow
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    $repo = 'ewilazarus/chyron'
    $file = 'chyron.exe'
    $version = $env:CHYRON_VERSION
    $folder = Join-Path $env:LOCALAPPDATA 'Programs\chyron'
    $exe = Join-Path $folder $file
    $new = Join-Path $folder 'chyron.new.exe'

    New-Item -ItemType Directory -Force $folder | Out-Null
    $from = if ($version) { "download/$version" } else { 'latest/download' }
    Write-Host 'Downloading Chyron...'
    try {
        Invoke-WebRequest -UseBasicParsing "https://github.com/$repo/releases/$from/$file" -OutFile $new
    } catch {
        # A private repository only answers someone who is signed in.
        if (-not (Get-Command gh -ErrorAction SilentlyContinue)) {
            throw 'The download failed. If the repository is private, install gh and run: gh auth login'
        }
        $which = @(if ($version) { $version })
        gh release download @which --repo $repo --pattern $file --output $new --clobber
        if ($LASTEXITCODE -ne 0) { throw 'The download failed.' }
    }

    $running = @(Get-Process chyron -ErrorAction SilentlyContinue | Where-Object { $_.SessionId -eq (Get-Process -Id $PID).SessionId })
    if ($running) {
        $running | Stop-Process -Force
        $running | Wait-Process -Timeout 10 -ErrorAction SilentlyContinue
    }
    foreach ($try in 1..20) { # Windows can hold on to the file for a moment after the program ended
        try {
            if (Test-Path $exe) { Remove-Item -Force $exe }
            Move-Item $new $exe
            break
        } catch {
            if ($try -eq 20) { throw }
            Start-Sleep -Milliseconds 500
        }
    }

    $path = [Environment]::GetEnvironmentVariable('Path', 'User')
    if (($path -split ';') -notcontains $folder) {
        [Environment]::SetEnvironmentVariable('Path', ((@($path -split ';') + $folder | Where-Object { $_ }) -join ';'), 'User')
    }
    if (($env:Path -split ';') -notcontains $folder) { $env:Path += ";$folder" }
    $shortcut = (New-Object -ComObject WScript.Shell).CreateShortcut((Join-Path ([Environment]::GetFolderPath('Programs')) 'Chyron.lnk'))
    $shortcut.TargetPath = $exe
    $shortcut.Save()
    Start-Process $exe

    Write-Host 'Installed. The bar shows once something is posted:'
    Write-Host '  chyron set hello --text "Hello"'
}
