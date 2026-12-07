param([int]$Seconds = 120)
$ErrorActionPreference = 'Stop'
$deadline = (Get-Date).AddSeconds($Seconds)
$count = 0
while ((Get-Date) -lt $deadline) {
    foreach ($port in 8081..8086) {
        $response = Invoke-RestMethod "http://localhost:$port/health" -TimeoutSec 5
        if ($response.status -ne 'ok') { throw "Service $port is unhealthy" }
        $count++
    }
    Invoke-RestMethod 'http://localhost:8082/products/p-7' -TimeoutSec 5 | Out-Null
    try { Invoke-WebRequest 'http://localhost:8082/products/missing' -TimeoutSec 5 | Out-Null; throw 'Expected HTTP 404' }
    catch { if ([int]$_.Exception.Response.StatusCode -ne 404) { throw } }
    Start-Sleep -Milliseconds 250
}
Write-Output "Completed $count health requests and catalog 200/404 probes."
