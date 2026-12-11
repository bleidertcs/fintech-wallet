# ==============================================================================
# SCRIPT DE COMPILACION Y PUBLICACION OCI (GHCR + ESPEJO DOCKER HUB - POWERSHELL)
# Lee las versiones desde .release-please-manifest.json y publica con la
# nomenclatura OCI por componente:
#   - Primario: ghcr.io/<GhcrOwner>/fintech-wallet/<servicio>:<version>
#   - Espejo  : docker.io/<HubUser>/fintech-wallet-<servicio>:<version>
#
# Uso:
#   .\scripts\push-images.ps1
#   .\scripts\push-images.ps1 -GhcrOwner "bleidertcs" -HubUser "bleiderc" -PushMirror
# ==============================================================================

param(
    [string]$GhcrOwner = "bleidertcs",
    [string]$HubUser = "bleiderc",
    [switch]$PushMirror,
    [string]$LogFile = "push-images.log"
)

$ghcrOwnerLower = $GhcrOwner.ToLower()
$hubUserLower = $HubUser.ToLower()

try { Start-Transcript -Path $LogFile -Append -ErrorAction SilentlyContinue } catch {}

function Log-Step {
    param([string]$Message, [ConsoleColor]$Color = [ConsoleColor]::White)
    $ts = Get-Date -Format "yyyy-MM-dd HH:mm:ss"
    Write-Host "[$ts] $Message" -ForegroundColor $Color
}

$manifestVersions = @{}
if (Test-Path ".release-please-manifest.json") {
    $raw = Get-Content ".release-please-manifest.json" -Raw | ConvertFrom-Json
    foreach ($p in $raw.PSObject.Properties) { $manifestVersions[$p.Name] = $p.Value }
}
function Get-Version([string]$Key) {
    if ($manifestVersions.ContainsKey($Key) -and $manifestVersions[$Key]) { return $manifestVersions[$Key] }
    return "1.0.0"
}

$gitSha = try { (git rev-parse --short HEAD 2>$null).Trim() } catch { "local" }
if (-not $gitSha) { $gitSha = "local" }
$buildDate = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")

Log-Step "============================================================" Cyan
Log-Step " FINTECH WALLET - BUILD & PUSH OCI (POWERSHELL)" Cyan
Log-Step " GHCR Primario: ghcr.io/$ghcrOwnerLower/fintech-wallet/<svc>:<ver>" Cyan
Log-Step " Docker Hub   : docker.io/$hubUserLower/fintech-wallet-<svc>:<ver> (Mirror=$PushMirror)" Cyan
Log-Step "============================================================" Cyan

$podmanCmd = if (Get-Command podman -ErrorAction SilentlyContinue) { "podman" } elseif (Get-Command podman.exe -ErrorAction SilentlyContinue) { "podman.exe" } elseif (Get-Command docker -ErrorAction SilentlyContinue) { "docker" } else { "podman" }

$check = & $podmanCmd info 2>&1
if ($LASTEXITCODE -ne 0) {
    Log-Step "ERROR CRITICO: No se pudo conectar a $podmanCmd." Red
    try { Stop-Transcript -ErrorAction SilentlyContinue } catch {}
    exit 1
}

$services = @(
    @{ Name = "frontend"; Path = "./frontend"; Key = "frontend"; File = "./frontend/Containerfile" },
    @{ Name = "auth-service"; Path = "./backend-nestjs/auth-service"; Key = "backend-nestjs/auth-service"; File = "./backend-nestjs/auth-service/Containerfile" },
    @{ Name = "user-service"; Path = "./backend-nestjs/user-service"; Key = "backend-nestjs/user-service"; File = "./backend-nestjs/user-service/Containerfile" },
    @{ Name = "transaction-service"; Path = "./backend-nestjs/transaction-service"; Key = "backend-nestjs/transaction-service"; File = "./backend-nestjs/transaction-service/Containerfile" },
    @{ Name = "notification-service"; Path = "./backend-nestjs/notification-service"; Key = "backend-nestjs/notification-service"; File = "./backend-nestjs/notification-service/Containerfile" },
    @{ Name = "worker-service"; Path = "./backend-nestjs/worker-service"; Key = "backend-nestjs/worker-service"; File = "./backend-nestjs/worker-service/Containerfile" }
)

$sw = [System.Diagnostics.Stopwatch]::StartNew()
$i = 0
foreach ($s in $services) {
    $i++
    $ver = Get-Version $s.Key
    $ghcrImg = "ghcr.io/$ghcrOwnerLower/fintech-wallet/$($s.Name):$ver"
    $mirrorImg = "docker.io/$hubUserLower/fintech-wallet-$($s.Name):$ver"

    Log-Step "[$i/$($services.Count)] [BUILD] $($s.Name) v$ver -> $ghcrImg" Yellow
    & $podmanCmd build --platform linux/amd64 `
        --build-arg "APP_VERSION=$ver" `
        --build-arg "GIT_SHA=$gitSha" `
        --build-arg "BUILD_DATE=$buildDate" `
        -f $s.File -t $ghcrImg -t $mirrorImg $s.Path
    if ($LASTEXITCODE -ne 0) {
        Log-Step "ERROR CRITICO: Fallo build de $($s.Name)" Red
        try { Stop-Transcript -ErrorAction SilentlyContinue } catch {}
        exit 1
    }

    Log-Step "[$i/$($services.Count)] [PUSH GHCR] $ghcrImg" Cyan
    & $podmanCmd push $ghcrImg
    if ($LASTEXITCODE -ne 0) {
        Log-Step "ERROR CRITICO: Fallo push GHCR de $ghcrImg" Red
        try { Stop-Transcript -ErrorAction SilentlyContinue } catch {}
        exit 1
    }

    if ($PushMirror) {
        Log-Step "[$i/$($services.Count)] [PUSH MIRROR] $mirrorImg" Cyan
        & $podmanCmd push $mirrorImg
        if ($LASTEXITCODE -ne 0) {
            Log-Step "ERROR CRITICO: Fallo push Docker Hub de $mirrorImg" Red
            try { Stop-Transcript -ErrorAction SilentlyContinue } catch {}
            exit 1
        }
    }
}

& $podmanCmd image prune -f 2>&1 | Out-Null
$sw.Stop()
Log-Step "Publicacion completada en $([math]::Round($sw.Elapsed.TotalSeconds, 2))s." Green
try { Stop-Transcript -ErrorAction SilentlyContinue } catch {}
