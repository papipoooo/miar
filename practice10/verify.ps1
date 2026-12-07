param([int]$TimeoutSeconds = 120)
$ErrorActionPreference = 'Stop'
$services = @('accounts','catalog','carts','delivery','payments','orders')
$deadline = (Get-Date).AddSeconds($TimeoutSeconds)
do {
    try {
        $targets = Invoke-RestMethod 'http://localhost:9090/api/v1/targets' -TimeoutSec 5
        $active = @($targets.data.activeTargets | Where-Object { $_.labels.job -eq 'marketplace' -and $_.health -eq 'up' })
        if ($active.Count -ne 6) { throw "Expected six UP targets, got $($active.Count)" }
        foreach ($service in $services) {
            $query = [uri]::EscapeDataString("sum(http_requests_total{service=`"$service`"})")
            $result = Invoke-RestMethod "http://localhost:9090/api/v1/query?query=$query" -TimeoutSec 5
            if ($result.data.result.Count -eq 0 -or [double]$result.data.result[0].value[1] -le 0) { throw "Missing request metrics: $service" }
            $logQuery = [uri]::EscapeDataString("{job=`"marketplace`",service=`"$service`"}")
            $logs = Invoke-RestMethod "http://localhost:3100/loki/api/v1/query_range?query=$logQuery&limit=1" -TimeoutSec 5
            if ($logs.data.result.Count -eq 0) { throw "Missing logs: $service" }
            Write-Output "$service : UP, request metrics present, Loki logs present"
        }
        $warnQuery = [uri]::EscapeDataString('{job="marketplace",service="catalog",level="WARN"} | json')
        $warn = Invoke-RestMethod "http://localhost:3100/loki/api/v1/query_range?query=$warnQuery&limit=1" -TimeoutSec 5
        if ($warn.data.result.Count -eq 0) { throw 'Missing catalog WARN logs' }
        $health = Invoke-RestMethod 'http://localhost:3000/api/health' -TimeoutSec 5
        if ($health.database -ne 'ok') { throw 'Grafana health check failed' }
        Invoke-WebRequest 'http://localhost:12345/-/ready' -TimeoutSec 5 | Out-Null
        Write-Output 'PASS: six targets, all six metric series and log streams, catalog WARN, Grafana and Alloy readiness.'
        exit 0
    } catch {
        if ((Get-Date) -ge $deadline) { throw }
        Start-Sleep -Seconds 5
    }
} while ($true)
