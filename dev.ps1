param([ValidateSet(4200)][int]$Port = 4200, [string]$BindAddress = '127.0.0.1', [switch]$Lan)
$ErrorActionPreference = 'Stop'
Push-Location $PSScriptRoot
$server = $null
$buildDir = Join-Path $PSScriptRoot ('bin/dev-' + $PID)
$stamp = Join-Path $buildDir 'version'
function Get-SourceState($roots, $filter) {
    $entries = foreach ($root in $roots) {
        Get-ChildItem -LiteralPath $root -Force | Where-Object {
            $_.Name -notin '.git','bin','vendor','node_modules'
        } | ForEach-Object {
            if ($_.PSIsContainer) {
                if (!($_.Attributes -band [IO.FileAttributes]::ReparsePoint)) {
                    Get-SourceState @($_.FullName) $filter
                }
            } elseif ($_.Name -match $filter) {
                "$($_.FullName)|$($_.Length)|$($_.LastWriteTimeUtc.Ticks)"
            }
        }
    }
    $entries
}
function Publish-Revision {
    [IO.File]::WriteAllText($stamp, [guid]::NewGuid().ToString('N'))
}
function Get-Protocol {
    $certificate = $env:TLS_CERT_FILE
    if ($null -eq $certificate -and (Test-Path -LiteralPath '.env')) {
        $setting = Get-Content -LiteralPath '.env' | Where-Object { $_ -match '^\s*TLS_CERT_FILE\s*=' } | Select-Object -First 1
        if ($setting) { $certificate = ($setting -split '=', 2)[1].Trim().Trim([char[]]@('"', "'")) }
    }
    if ($certificate) { 'https' } else { 'http' }
}
try {
    if ($Lan -and $PSBoundParameters.ContainsKey('BindAddress')) { throw 'Choose either -Lan or -BindAddress.' }
    if ($Lan) { $BindAddress = [Net.IPAddress]::Any.ToString() }
    $probe = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Parse($BindAddress), $Port)
    try { $probe.Start() }
    catch { throw "Cannot listen on $BindAddress port $Port. Stop the previous Beauty Hub server before starting another." }
    finally { $probe.Stop() }
    [void][IO.Directory]::CreateDirectory($buildDir)
    $env:SHOP_DEV_STAMP = $stamp
    $env:BIND_ADDRESS = $BindAddress
    $lastGo = $null
    $lastWeb = $null
    while ($true) {
        $go = (Get-SourceState @('.') '(\.go$|^go\.(mod|sum)$|^\.env$|^server\.(pem|key)$)') -join "`n"
        $web = (Get-SourceState @('views','assets') '.') -join "`n"
        if ($go -ne $lastGo) {
            $lastGo = $go
            $next = Join-Path $buildDir ('shop-' + [guid]::NewGuid().ToString('N') + '.exe')
            & go build -o $next .
            if ($LASTEXITCODE -eq 0) {
                & $next -migrate
                if ($LASTEXITCODE -ne 0) {
                    Remove-Item -LiteralPath $next -ErrorAction SilentlyContinue
                    Write-Warning "MySQL migration failed. Correct the database setup and save a Go file or .env to retry."
                    Start-Sleep -Milliseconds 350
                    continue
                }
                if ($server) {
                    if (!$server.HasExited) { $server.Kill(); $server.WaitForExit() }
                    Remove-Item -LiteralPath $binary -ErrorAction SilentlyContinue
                }
                $binary = $next
                Publish-Revision
                $server = Start-Process -FilePath $binary -ArgumentList '-no-reload' -WorkingDirectory $PSScriptRoot -NoNewWindow -PassThru
                $protocol = Get-Protocol
                if ($Lan) {
                    Write-Host "Serving ${protocol}://127.0.0.1:$Port/ with live reload"
                    $interfaces = [Net.NetworkInformation.NetworkInterface]::GetAllNetworkInterfaces()
                    foreach ($adapter in $interfaces) {
                        if ($adapter.OperationalStatus -ne 'Up' -or $adapter.NetworkInterfaceType -eq 'Loopback') { continue }
                        foreach ($address in $adapter.GetIPProperties().UnicastAddresses) {
                            if ($address.Address.AddressFamily -eq 'InterNetwork' -and $address.Address.ToString() -notlike '169.254.*') {
                                Write-Host "LAN ($($adapter.Name)) ${protocol}://$($address.Address):$Port/"
                            }
                        }
                    }
                } else {
                    Write-Host "Serving $([UriBuilder]::new($protocol, $BindAddress, $Port).Uri.AbsoluteUri) with live reload"
                }
            } else {
                Write-Warning 'Build failed. Save a Go file to retry. The previous server is still available if it was running.'
                if ($web -ne $lastWeb -and $server -and !$server.HasExited) { Publish-Revision }
            }
        } elseif ($web -ne $lastWeb -and $server) {
            Publish-Revision
        }
        $lastWeb = $web
        Start-Sleep -Milliseconds 350
    }
} finally {
    if ($server -and !$server.HasExited) { $server.Kill(); $server.WaitForExit() }
    if ($binary -and (Test-Path -LiteralPath $binary)) { Remove-Item -LiteralPath $binary }
    if (Test-Path -LiteralPath $stamp) { Remove-Item -LiteralPath $stamp }
    Pop-Location
}
