#!/usr/bin/env bash
# ==============================================================================
# SCRIPT DE COMPILACIÓN Y PUBLICACIÓN OCI (GHCR + ESPEJO DOCKER HUB - BASH)
# Lee las versiones desde .release-please-manifest.json y publica con la
# nomenclatura OCI por componente:
#   - Primario: ghcr.io/<GHCR_OWNER>/fintech-wallet/<servicio>:<version>
#   - Espejo  : docker.io/<HUB_USER>/fintech-wallet-<servicio>:<version>
#
# Uso:
#   ./scripts/push-images.sh [--mirror]
# ==============================================================================

set -euo pipefail

LOG_FILE="push-images.log"
exec > >(tee -a "${LOG_FILE}") 2>&1

GHCR_OWNER="$(echo "${GHCR_OWNER:-bleidertcs}" | tr '[:upper:]' '[:lower:]')"
HUB_USER="$(echo "${DOCKER_HUB_USER:-bleiderc}" | tr '[:upper:]' '[:lower:]')"
PUSH_MIRROR=false

for arg in "$@"; do
    case "${arg}" in
        --mirror|-m) PUSH_MIRROR=true ;;
    esac
done

if command -v podman &>/dev/null; then
    CONTAINER_ENGINE="podman"
elif command -v docker &>/dev/null; then
    CONTAINER_ENGINE="docker"
else
    echo "ERROR CRÍTICO: No se encontró Podman ni Docker."
    exit 1
fi

get_version() {
    local key="$1"
    if [[ -f ".release-please-manifest.json" ]]; then
        local ver
        ver=$(grep -E "\"${key}\"" .release-please-manifest.json | sed -E 's/.*: *"([^"]+)".*/\1/' | head -n1 || true)
        if [[ -n "${ver}" ]]; then
            echo "${ver}"
            return
        fi
    fi
    echo "1.0.0"
}

GIT_SHA="$(git rev-parse --short HEAD 2>/dev/null || echo 'local')"
BUILD_DATE="$(date -u +'%Y-%m-%dT%H:%M:%SZ')"

SERVICES=(
    "frontend|frontend|./frontend|./frontend/Containerfile"
    "auth-service|backend-nestjs/auth-service|./backend-nestjs/auth-service|./backend-nestjs/auth-service/Containerfile"
    "user-service|backend-nestjs/user-service|./backend-nestjs/user-service|./backend-nestjs/user-service/Containerfile"
    "transaction-service|backend-nestjs/transaction-service|./backend-nestjs/transaction-service|./backend-nestjs/transaction-service/Containerfile"
    "notification-service|backend-nestjs/notification-service|./backend-nestjs/notification-service|./backend-nestjs/notification-service/Containerfile"
    "worker-service|backend-nestjs/worker-service|./backend-nestjs/worker-service|./backend-nestjs/worker-service/Containerfile"
)

for item in "${SERVICES[@]}"; do
    IFS="|" read -r name mkey path cfile <<< "${item}"
    ver="$(get_version "${mkey}")"
    ghcr_img="ghcr.io/${GHCR_OWNER}/fintech-wallet/${name}:${ver}"
    mirror_img="docker.io/${HUB_USER}/fintech-wallet-${name}:${ver}"

    echo "==> [BUILD] ${name} v${ver} -> ${ghcr_img}"
    ${CONTAINER_ENGINE} build --platform linux/amd64 \
        --build-arg "APP_VERSION=${ver}" \
        --build-arg "GIT_SHA=${GIT_SHA}" \
        --build-arg "BUILD_DATE=${BUILD_DATE}" \
        -f "${cfile}" -t "${ghcr_img}" -t "${mirror_img}" "${path}"

    echo "==> [PUSH GHCR] ${ghcr_img}"
    ${CONTAINER_ENGINE} push "${ghcr_img}"

    if [[ "${PUSH_MIRROR}" == true ]]; then
        echo "==> [PUSH MIRROR] ${mirror_img}"
        ${CONTAINER_ENGINE} push "${mirror_img}"
    fi
done

${CONTAINER_ENGINE} image prune -f || true
echo "Publicación OCI completada."
