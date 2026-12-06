param([int]$Port = 8080, [string]$BindAddress = '127.0.0.1')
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
try {
    if ($Port -lt 1 -or $Port -gt 65535) { throw 'Invalid port' }
    $probe = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Parse($BindAddress), $Port)
    try { $probe.Start() } finally { $probe.Stop() }
    [void][IO.Directory]::CreateDirectory($buildDir)
    $env:SHOP_DEV_STAMP = $stamp
    $env:BIND_ADDRESS = $BindAddress
    $env:PORT = "$Port"
    $lastGo = $null
    $lastWeb = $null
    while ($true) {
        $go = (Get-SourceState @('.') '(\.go$|^go\.(mod|sum)$|^\.env$)') -join "`n"
        $web = (Get-SourceState @('views','assets') '.') -join "`n"
        if ($go -ne $lastGo) {
            $lastGo = $go
            $next = Join-Path $buildDir ('shop-' + [guid]::NewGuid().ToString('N') + '.exe')
            & go build -o $next .
            if ($LASTEXITCODE -eq 0) {
                if ($server) {
                    if (!$server.HasExited) { $server.Kill(); $server.WaitForExit() }
                    Remove-Item -LiteralPath $binary -ErrorAction SilentlyContinue
                }
                $binary = $next
                Publish-Revision
                $server = Start-Process -FilePath $binary -WorkingDirectory $PSScriptRoot -NoNewWindow -PassThru
                Write-Host "Serving $([UriBuilder]::new('http', $BindAddress, $Port).Uri.AbsoluteUri) with live reload"
            } else { Write-Warning 'Build failed. Save a Go file to retry.' }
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
