# ==============================================================================
# PRUEBA DE ALTA CONCURRENCIA Y CONSERVACION FINANCIERA (FinTech Wallet)
# - Sin dependencias externas (usa PowerShell 7 ForEach-Object -Parallel)
# - Valida INV-01 (conservacion exacta de saldos), idempotencia y latencia p50/p95/p99
# ==============================================================================

param (
    [string]$BaseUrl = "http://localhost",
    [int]$Users = 6,
    [int]$TotalTransfers = 120,
    [int]$Concurrency = 30,
    [int]$DuplicateBurst = 15,
    [decimal]$TransferAmount = 10.00
)

$ErrorActionPreference = "Stop"
if ($Users -lt 2) { throw "Users debe ser >= 2" }

$runId = (Get-Date -Format "yyyyMMddHHmmss") + "-" + (Get-Random -Minimum 1000 -Maximum 9999)
$password = "LoadTest123!"

Write-Host "============================================================" -ForegroundColor Cyan
Write-Host " PRUEBA DE ALTA CONCURRENCIA (HIGH DEMAND) - FINTECH WALLET" -ForegroundColor Cyan
Write-Host "============================================================" -ForegroundColor Cyan
Write-Host " Target         : $BaseUrl"
Write-Host " Usuarios pool  : $Users"
Write-Host " Transferencias : $TotalTransfers (concurrencia: $Concurrency hilos)"
Write-Host " Burst idemp.   : $DuplicateBurst peticiones con la misma clave"
Write-Host " Monto por tx   : $TransferAmount"
Write-Host " Run ID         : $runId"
Write-Host ""

# ------------------------------------------------------------------------------
# [1/4] Creacion de cuentas aisladas para la prueba
# ------------------------------------------------------------------------------
Write-Host "[1/4] Creando $Users usuarios aislados y registrando saldos iniciales..." -ForegroundColor Yellow
$pool = @()
[decimal]$initialTotal = 0

for ($i = 1; $i -le $Users; $i++) {
    $email = "loadtest.$runId.$i@fintech.com"
    $regBody = @{ name = "Load User $i"; email = $email; password = $password } | ConvertTo-Json
    $null = Invoke-RestMethod -Uri "$BaseUrl/auth/register" -Method Post -ContentType "application/json" -Body $regBody -TimeoutSec 15
    $profile = Invoke-RestMethod -Uri "$BaseUrl/users/profile/by-email/$email" -Method Get -TimeoutSec 15

    [decimal]$bal = [decimal]$profile.balance
    $initialTotal += $bal
    $pool += [pscustomobject]@{
        Id      = [int64]$profile.id
        Email   = $email
        Initial = $bal
    }
}
$userIds = $pool | ForEach-Object { $_.Id }
Write-Host ("  [OK] {0} usuarios creados | Saldo total inicial: {1:N2}" -f $pool.Count, $initialTotal) -ForegroundColor Green
Write-Host ""

# ------------------------------------------------------------------------------
# [2/4] Tormenta de Idempotencia (misma clave en paralelo)
# ------------------------------------------------------------------------------
Write-Host "[2/4] Ejecutando burst de idempotencia ($DuplicateBurst hilos, 1 clave)..." -ForegroundColor Yellow
$dupKey = "load-dup-$runId"
$dupFrom = $pool[0].Id
$dupTo = $pool[1].Id

$dupResults = 1..$DuplicateBurst | ForEach-Object -Parallel {
    $body = @{
        fromUserId = $using:dupFrom
        toUserId   = $using:dupTo
        amount     = [double]$using:TransferAmount
    } | ConvertTo-Json
    $sw = [System.Diagnostics.Stopwatch]::StartNew()
    $code = 0
    try {
        $resp = Invoke-WebRequest -Uri "$using:BaseUrl/transactions/transfer" `
            -Method Post `
            -ContentType "application/json" `
            -Headers @{ "X-Idempotency-Key" = $using:dupKey } `
            -Body $body `
            -TimeoutSec 30 `
            -SkipHttpErrorCheck
        $code = [int]$resp.StatusCode
    } catch {
        $code = -1
    }
    $sw.Stop()
    [pscustomobject]@{ Status = $code; LatencyMs = $sw.Elapsed.TotalMilliseconds }
} -ThrottleLimit $DuplicateBurst

$dupOk = ($dupResults | Where-Object { $_.Status -in 200, 201 }).Count
$dupBlocked = ($dupResults | Where-Object { $_.Status -in 400, 409 }).Count
$dup5xx = ($dupResults | Where-Object { $_.Status -ge 500 -or $_.Status -lt 0 }).Count
Write-Host ("  -> Exitosas: {0} (esperado: 1) | Bloqueadas (400/409): {1} | 5xx/Err: {2}" -f $dupOk, $dupBlocked, $dup5xx) `
    -ForegroundColor $(if ($dupOk -eq 1 -and $dup5xx -eq 0) { "Green" } else { "Red" })
Write-Host ""

# ------------------------------------------------------------------------------
# [3/4] Carga Sostenida de Alta Concurrencia (transferencias cruzadas)
# ------------------------------------------------------------------------------
Write-Host "[3/4] Ejecutando $TotalTransfers transferencias concurrentes ($Concurrency hilos)..." -ForegroundColor Yellow

$jobs = for ($t = 1; $t -le $TotalTransfers; $t++) {
    $fromIdx = ($t - 1) % $pool.Count
    $toIdx = ($fromIdx + 1 + (($t - 1) % ($pool.Count - 1))) % $pool.Count
    [pscustomobject]@{
        Idx  = $t
        From = $pool[$fromIdx].Id
        To   = $pool[$toIdx].Id
        Key  = "load-tx-$runId-$t"
    }
}

$loadTimer = [System.Diagnostics.Stopwatch]::StartNew()
$txResults = $jobs | ForEach-Object -Parallel {
    $body = @{
        fromUserId = $_.From
        toUserId   = $_.To
        amount     = [double]$using:TransferAmount
    } | ConvertTo-Json
    $sw = [System.Diagnostics.Stopwatch]::StartNew()
    $code = 0
    try {
        $resp = Invoke-WebRequest -Uri "$using:BaseUrl/transactions/transfer" `
            -Method Post `
            -ContentType "application/json" `
            -Headers @{ "X-Idempotency-Key" = $_.Key } `
            -Body $body `
            -TimeoutSec 30 `
            -SkipHttpErrorCheck
        $code = [int]$resp.StatusCode
    } catch {
        $code = -1
    }
    $sw.Stop()
    [pscustomobject]@{ Status = $code; LatencyMs = $sw.Elapsed.TotalMilliseconds }
} -ThrottleLimit $Concurrency
$loadTimer.Stop()

$totalSec = [math]::Max($loadTimer.Elapsed.TotalSeconds, 0.001)
$rps = $TotalTransfers / $totalSec
$sorted = ($txResults | Select-Object -ExpandProperty LatencyMs | Sort-Object)
function Get-Percentile([double[]]$arr, [double]$p) {
    if ($arr.Count -eq 0) { return 0 }
    $idx = [int][math]::Ceiling(($p / 100.0) * $arr.Count) - 1
    if ($idx -lt 0) { $idx = 0 }
    if ($idx -ge $arr.Count) { $idx = $arr.Count - 1 }
    return $arr[$idx]
}

$p50 = Get-Percentile $sorted 50
$p95 = Get-Percentile $sorted 95
$p99 = Get-Percentile $sorted 99
$maxLat = ($sorted | Measure-Object -Maximum).Maximum

$okCount = ($txResults | Where-Object { $_.Status -in 200, 201 }).Count
$rejectedCount = ($txResults | Where-Object { $_.Status -in 400, 409, 422, 429 }).Count
$err5xxCount = ($txResults | Where-Object { $_.Status -ge 500 -or $_.Status -lt 0 }).Count

Write-Host ("  -> Duracion total : {0:N2} s | Throughput: {1:N2} req/s" -f $totalSec, $rps)
Write-Host ("  -> Latencia       : p50={0:N1} ms | p95={1:N1} ms | p99={2:N1} ms | max={3:N1} ms" -f $p50, $p95, $p99, $maxLat)
Write-Host ("  -> Respuestas     : 2xx={0} | 4xx={1} | 5xx/NetErr={2}" -f $okCount, $rejectedCount, $err5xxCount) `
    -ForegroundColor $(if ($err5xxCount -eq 0) { "Green" } else { "Red" })
Write-Host ""

# ------------------------------------------------------------------------------
# [4/4] Verificacion matematica de invariantes financieros (INV-01 / INV-02)
# ------------------------------------------------------------------------------
Write-Host "[4/4] Verificando conservacion exacta de saldos (INV-01)..." -ForegroundColor Yellow
[decimal]$finalTotal = 0
$negativeCount = 0

foreach ($u in $pool) {
    $profile = Invoke-RestMethod -Uri "$BaseUrl/users/profile/by-email/$($u.Email)" -Method Get -TimeoutSec 15
    [decimal]$bal = [decimal]$profile.balance
    $finalTotal += $bal
    if ($bal -lt 0) { $negativeCount++ }
    Write-Host ("  -> Usuario {0}: inicial={1:N2} -> final={2:N2}" -f $u.Id, $u.Initial, $bal)
}

$diff = $finalTotal - $initialTotal
$passed = ($diff -eq 0) -and ($negativeCount -eq 0) -and ($dupOk -eq 1) -and ($dup5xx -eq 0) -and ($err5xxCount -eq 0)

Write-Host ""
Write-Host "============================================================" -ForegroundColor Cyan
if ($passed) {
    Write-Host " [PASS] PRUEBA DE ALTA CONCURRENCIA SUPERADA" -ForegroundColor Green
    Write-Host ("  - Saldo total conservado : {0:N2} == {1:N2} (diff: 0.00)" -f $initialTotal, $finalTotal)
    Write-Host "  - Saldos negativos       : 0"
    Write-Host "  - Idempotencia exacta    : 1 OK / $dupBlocked bloqueadas"
    Write-Host "  - Errores 5xx / red      : 0"
    Write-Host ("  - Rendimiento            : {0:N2} req/s | p95={1:N1} ms | p99={2:N1} ms" -f $rps, $p95, $p99)
    Write-Host "============================================================" -ForegroundColor Cyan
    exit 0
} else {
    Write-Host " [FAIL] SE DETECTARON INCONSISTENCIAS O ERRORES" -ForegroundColor Red
    Write-Host ("  - Diff saldo total       : {0:N2} (inicial={1:N2}, final={2:N2})" -f $diff, $initialTotal, $finalTotal)
    Write-Host "  - Saldos negativos       : $negativeCount"
    Write-Host "  - Burst idempotencia     : OK=$dupOk (esperado 1), 5xx=$dup5xx"
    Write-Host "  - Errores 5xx carga      : $err5xxCount"
    Write-Host "============================================================" -ForegroundColor Cyan
    exit 1
}
