# Especificación de Diseño: Gestión de Versiones, Hardening OCI y Publicación CI/CD de Contenedores

- **Fecha:** 2026-12-09
- **Proyecto:** FinTech Wallet (`bleidertcs/fintech-wallet`)
- **Tamaño del trabajo:** Proyecto integral (6 imágenes de aplicación, Helm Chart OCI, pipelines GitHub Actions, Release Please, observabilidad OpenTelemetry y sincronización GitOps)

---

## 1. Intención y Motivación (El Porqué)

Actualmente, **FinTech Wallet** compila y etiqueta sus 6 imágenes de contenedor (`auth-service`, `user-service`, `transaction-service`, `notification-service`, `worker-service` y `frontend`) de forma manual mediante scripts locales (`deploy-k8s.ps1` / `deploy-k8s.sh`), sobrecargando un único repositorio de Docker Hub con prefijos de servicio en el tag (`bleiderc/fintech-wallet:<servicio>-1.0.0`), sin pipelines CI/CD, sin automatización de versiones SemVer, sin escaneo de vulnerabilidades ni firma criptográfica, y con `'service.version': '1.0.0'` fijo en código.

El objetivo de este diseño es establecer un ciclo profesional, automatizado y reproducible de **gestión de versiones, endurecimiento OCI y publicación continua en contenedores (CI/CD + GitOps)** que garantice trazabilidad extremo a extremo desde el commit hasta el pod en ejecución y las trazas en SigNoz.

---

## 2. Objetivos, No-Objetivos y Anti-Objetivos

### Objetivos (Goals)
1. **Topología OCI estándar (1 repositorio por componente)** con publicación dual:
   - **Primario (GHCR):** `ghcr.io/bleidertcs/fintech-wallet/<componente>:<tag>` (autenticación nativa con `GITHUB_TOKEN`).
   - **Espejo (Docker Hub):** `docker.io/bleiderc/fintech-wallet-<componente>:<tag>` (activo automáticamente cuando existen los secretos `DOCKERHUB_USERNAME` y `DOCKERHUB_TOKEN`).
2. **Versionado SemVer independiente por componente** automatizado con **Release Please** basado en *Conventional Commits*, sincronizando atómicamente `package.json`, `CHANGELOG.md`, `k8s/helm/fintech-wallet/values.yaml`, `k8s/02-microservices/<servicio>.yaml`, `k8s/03-frontend.yaml` y `k8s/helm/fintech-wallet/Chart.yaml`.
3. **Política estricta de etiquetado e inmutabilidad**:
   - Releases oficiales en `main`: `:X.Y.Z`, `:X.Y`, `:sha-<7chars>` y `:latest` (este último publicado únicamente en el registro en releases estables, jamás referenciado en manifiestos).
   - Publicación inicial de línea base (`1.0.0`): soporte `workflow_dispatch` (`publish_baseline: true`) en `release-please.yml` para publicar y firmar en ambos registros las 6 imágenes `1.0.0` y el Helm Chart OCI `1.0.0` apenas se integre `podman` en `main`.
   - Pre-producción en rama `podman`: `:podman` y `:sha-<7chars>`.
   - Pull Requests hacia `main` o `podman`: compilación y escaneo sin publicación (`push: false`).
   - Soporte opcional de `image.digest` (`@sha256:...`) en todos los templates de Helm y eliminación de tags `:latest` en dependencias de infraestructura (`edoburu/pgbouncer` y `dpage/pgadmin4`).
4. **Hardening completo de imágenes (`linux/amd64`)**:
   - Imágenes base oficiales fijadas por versión (`docker.io/library/node:24.22.3-alpine3.24` y `docker.io/library/nginx:1.27-alpine`).
   - Gestión reproducible de dependencias con `corepack` + `pnpm install --frozen-lockfile` y montajes de caché BuildKit (`--mount=type=cache,target=/pnpm/store`).
   - Ejecución estricta sin privilegios (`USER node` en backend; `USER nginx` en puerto interno `8080` en `frontend` con `pid /tmp/nginx.pid`).
   - `HEALTHCHECK` nativo en los 6 `Containerfile`s apuntando a las rutas reales de salud, manejo limpio de señales (`dumb-init`), etiquetas estándar OCI (`org.opencontainers.image.*`) y paridad `.dockerignore` + `.containerignore`.
5. **Trazabilidad de versión en Observabilidad (OpenTelemetry)**:
   - Inyección de `APP_VERSION` / `OTEL_SERVICE_VERSION` en tiempo de build y despliegue para que los 5 microservicios NestJS (`tracing.ts`) y el SPA React (`telemetry.js` vía `VITE_APP_VERSION`) reporten la versión exacta en SigNoz.
6. **Seguridad Zero-Secret de Cadena de Suministro y Quality Gates realistas**:
   - Gate bloqueante en compilación (`pnpm run build`), tests unitarios (`jest --passWithNoTests`, corrigiendo el test desactualizado `app.controller.spec.ts` de `user-service`) y `helm lint`, manteniendo ESLint como advertencia informativa (`continue-on-error: true`, sin `--fix`) para no romper CI por deuda histórica de estilo.
   - Escaneo de vulnerabilidades con **Trivy** (subida SARIF + bloqueo en `CRITICAL` con solución disponible), generación nativa en BuildKit de **SBOM** y **SLSA Provenance**, y firma criptográfica sin llaves (**Sigstore Cosign Keyless OIDC**) en GHCR para imágenes y Helm Chart OCI.
7. **Entrega Continua (CD), Helm Chart OCI y Alineación Local**:
   - Empaquetado, publicación y firma del Helm Chart en `oci://ghcr.io/bleidertcs/charts/fintech-wallet`.
   - Manifiesto declarativo GitOps para ArgoCD en `k8s/argocd/application.yaml`.
   - Alineación de `compose.yaml`, `deploy-k8s.ps1` y `deploy-k8s.sh` para leer las versiones vigentes desde `.release-please-manifest.json`, aplicar `k8s/02-microservices/` y usar la nueva nomenclatura OCI sin deriva entre entorno local (Podman/Kind/K3s) y CI/CD.

### No-Objetivos (Non-Goals)
- Compilación multi-arquitectura (`linux/arm64`) con emulación QEMU: por decisión explícita se compila únicamente `linux/amd64` para maximizar la velocidad en runners de GitHub Actions.
- Despliegue imperativo directo (`kubectl apply` contra un clúster remoto privado desde GitHub Actions): la entrega continua al clúster se modela vía GitOps (ArgoCD).
- Remediación masiva de reglas de estilo ESLint en código existente o migración a un workspace único raíz de `pnpm`.

### Anti-Objetivos (Anti-Goals — Qué haría fallar la solución aunque "funcione")
- **Bucles infinitos de CI** o sobrescritura de versiones entre servicios no relacionados al hacer un release independiente.
- **Sobrescribir un Helm Chart OCI ya firmado en GHCR** con la misma versión `Chart.yaml`.
- **Fallo del pipeline cuando aún no se configuró `DOCKERHUB_TOKEN`**: GHCR debe publicar siempre con `GITHUB_TOKEN`, y el espejo a Docker Hub debe activarse condicionalmente cuando las credenciales estén configuradas (emitiendo un `::warning::` claro si faltan).
- **Romper el flujo local con Podman / Kind (`deploy-k8s.ps1`, `deploy-k8s.sh`, `compose.yaml`)** al cambiar el puerto interno del contenedor `frontend` de `80` a `8080`, al separar `k8s/02-microservices/` o al cambiar los nombres de imagen.
- **Usar `:latest` en cualquier manifiesto de Kubernetes, Helm o Compose**.

---

## 3. Restricciones Técnicas Detectadas y Decisiones de Resolución

1. **Docker Buildx e Ignore Files:** El repositorio solo posee archivos `.containerignore`. Docker BuildKit en GitHub Actions ignora `.containerignore` y exige `.dockerignore` en cada contexto de build (`./frontend/.dockerignore`, `./backend-nestjs/<servicio>/.dockerignore` y `./.dockerignore`).
2. **Colisión de `x-release-please-version` en manifiestos K8s compartidos (Decisión acordada):**
   - El actualizador `generic` de Release Please reemplaza todas las marcas `x-release-please-version` dentro de un mismo archivo sin filtro por componente.
   - Para mantener SemVer independiente 100% declarativo sin que liberar `auth-service` sobrescriba los otros 4 servicios, **`k8s/02-microservices.yaml` se divide en `k8s/02-microservices/<servicio>.yaml`** (`auth-service.yaml`, `user-service.yaml`, `transaction-service.yaml`, `notification-service.yaml`, `worker-service.yaml`). `kubectl apply -f k8s/02-microservices/` aplica todos los archivos del directorio de forma nativa en `deploy-k8s.ps1`, `deploy-k8s.sh` y `README.md`.
3. **Uniformidad de rutas `/health` entre servicios, `HEALTHCHECK` y Helm (Decisión del diseñador):**
   - Actualmente `auth-service` y `user-service` exponen `/health/live`, `/health/ready`, `/health/startup` en `HealthController` (aunque `user-service` tiene `@Get('/health')` en `AppController`), mientras que `templates/auth-service.yaml` en Helm apuntaba a `/health` (causando 404 en despliegues Helm), y `worker-service` solo expone `/health`.
   - Se estandarizarán los `HealthController` (`@Get()` en `auth-service` y `@Get('live'|'ready'|'startup')` en `worker-service`) y los templates de Helm (`templates/*-service.yaml`) para usar `/health/startup`, `/health/live` y `/health/ready`, coincidiendo exactamente con `k8s/02-microservices/*.yaml` y con el `HEALTHCHECK` de los `Containerfile`s (`/health/live`).
4. **Tests y Lint preexistentes (Decisión acordada):**
   - Se corregirá `backend-nestjs/user-service/src/app.controller.spec.ts` para validar `'User Service NestJS'` acorde a `AppController.getHello()`.
   - En `ci.yml`, `pnpm run build` y los tests unitarios (`pnpm test -- --passWithNoTests`) serán bloqueantes, mientras que ESLint se ejecutará en modo verificación sin mutar archivos e informativo (`continue-on-error: true`).
5. **Promoción `podman` -> `main` y Bootstrap de `1.0.0` (Decisión del diseñador):**
   - La rama `main` está 50 commits detrás de `podman` (contiene aún el monolito Java legado). Para evitar que Release Please escanee los 50 commits históricos al fusionar `podman` en `main` y genere saltos SemVer artificiales sobre la línea base `1.0.0`, `release-please-config.json` incluirá `bootstrap-sha` apuntando al último commit previo a los nuevos cambios (o configurable al integrar a `main`), y `release-please.yml` incorporará `workflow_dispatch` con input booleano `publish_baseline` para compilar, escanear, publicar en GHCR + Docker Hub y firmar con Cosign todas las imágenes `1.0.0` y el Helm Chart OCI `1.0.0` iniciales.
6. **Inmutabilidad del Helm Chart OCI frente a releases individuales de microservicios (Decisión del diseñador):**
   - Cuando solo cambia un microservicio, Release Please actualiza `k8s/helm/fintech-wallet/values.yaml` vía `extra-files`, pero no incrementa `Chart.yaml` (`version`). Para no sobrescribir nunca un artefacto OCI firmado en `oci://ghcr.io/bleidertcs/charts/fintech-wallet`, el job `publish-helm-chart` solo se ejecuta cuando el paquete `k8s/helm/fintech-wallet` libera una nueva versión de chart o cuando se dispara `publish_baseline: true`.
   - En consecuencia, `k8s/argocd/application.yaml` usará como fuente activa por defecto la ruta Git `k8s/helm/fintech-wallet` en `main` (para desplegar automáticamente cualquier cambio de tag en `values.yaml` apenas se fusione un Release PR) e incluirá comentada la configuración alternativa vía registro Helm OCI.

---

## 4. Enfoques Evaluados y Selección

### Enfoque A (Seleccionado): Workflows Modulares con Matriz Dinámica + Reusable Build Workflow (`_container-build.yml`)
- **Estructura:**
  - `.github/workflows/ci.yml`: Ejecuta en `pull_request` (`main`, `podman`) y `push` (`podman`). Usa `dorny/paths-filter` para detectar únicamente los componentes modificados, corre lint informativo + build + tests unitarios + `helm lint`, e invoca `_container-build.yml` (`push: false` en PR; publicación `:podman` y `:sha-<7chars>` en `push` a `podman`).
  - `.github/workflows/_container-build.yml`: Workflow reutilizable (`workflow_call`) parametrizado que encapsula Buildx (`linux/amd64`), caché GHA por componente, metadatos/tags OCI, SBOM/Provenance, escaneo Trivy y firma Cosign Keyless OIDC.
  - `.github/workflows/release-please.yml`: Ejecuta en `push` a `main` y `workflow_dispatch` (`publish_baseline`). Gestiona los Release PRs por componente; cuando un Release PR se fusiona (`releases_created == true`) o se solicita `publish_baseline == true`, construye dinámicamente la matriz de servicios a publicar, invoca `_container-build.yml` con sus versiones SemVer exactas, y publica/firma el Helm Chart OCI cuando corresponde.
- **Ventajas:** Cero duplicación de lógica de build/seguridad, compilación selectiva rápida y solución directa a la limitación de eventos `GITHUB_TOKEN`.

### Enfoque B (Descartado): Pipeline Monolítico Único (`cicd.yml`)
- **Trade-off:** Un solo archivo extenso con condicionales `if:` frágiles entre PR, pre-producción y release; difícil de mantener y reintentar parcialmente.

### Enfoque C (Descartado): Workflows Separados por Microservicio (7 archivos independientes)
- **Trade-off:** Multiplica por 7 la duplicación YAML y complica la coordinación atómica con Release Please y Helm.

---

## 5. Diseño Detallado de la Solución

### 5.1. Esquema de Nombres, Tags y Registros OCI

Para cada `<componente>` $\in$ `{auth-service, user-service, transaction-service, notification-service, worker-service, frontend}`:

| Registro | Rol | Repositorio OCI | Autenticación en CI |
| :--- | :--- | :--- | :--- |
| **GHCR** | Primario (por defecto en Helm/K8s) | `ghcr.io/bleidertcs/fintech-wallet/<componente>` | `secrets.GITHUB_TOKEN` (`packages: write`) |
| **Docker Hub** | Espejo público | `docker.io/bleiderc/fintech-wallet-<componente>` | `secrets.DOCKERHUB_USERNAME` + `secrets.DOCKERHUB_TOKEN` (condicional) |
| **GHCR Charts** | Registro Helm OCI | `oci://ghcr.io/bleidertcs/charts/fintech-wallet` | `secrets.GITHUB_TOKEN` (`packages: write`) |

**Política de Tags generados por evento:**
- **Pull Request (`main`, `podman`):** `ghcr.io/bleidertcs/fintech-wallet/<componente>:pr-<numero>` (cargado para escaneo Trivy, `push: false`).
- **Push a `podman` (Pre-producción):** `:podman`, `:sha-<7chars>`.
- **Release en `main` (`<componente>-vX.Y.Z`) o `publish_baseline`:** `:X.Y.Z`, `:X.Y`, `:sha-<7chars>`, `:latest`.

### 5.2. Configuración de Release Please (Monorepo Independiente)

1. **Normalización inicial a `1.0.0`:**
   - Actualizar `"version": "1.0.0"` en `backend-nestjs/auth-service/package.json`, `backend-nestjs/worker-service/package.json` y `frontend/package.json` para alinear los 6 componentes y `Chart.yaml`.
2. **`.release-please-manifest.json`**:
   ```json
   {
     "backend-nestjs/auth-service": "1.0.0",
     "backend-nestjs/user-service": "1.0.0",
     "backend-nestjs/transaction-service": "1.0.0",
     "backend-nestjs/notification-service": "1.0.0",
     "backend-nestjs/worker-service": "1.0.0",
     "frontend": "1.0.0",
     "k8s/helm/fintech-wallet": "1.0.0"
   }
   ```
3. **`release-please-config.json`**:
   - `include-component-in-tag: true`, `tag-separator: "-v"`, `separate-pull-requests: false`.
   - `bootstrap-sha` fijado al commit actual para que Release Please evalúe únicamente commits posteriores a la adopción del sistema de versionado.
   - Por cada servicio de aplicación (`release-type: node`), configuración `extra-files`:
     - `k8s/helm/fintech-wallet/values.yaml` (`type: yaml`, `jsonpath: $.authService.image.tag`, etc.).
     - Su manifiesto individual `k8s/02-microservices/<servicio>.yaml` (o `k8s/03-frontend.yaml` para `frontend`) con `type: generic`, actualizando las líneas marcadas con `# x-release-please-version` (`image:` y `OTEL_SERVICE_VERSION`).
   - Paquete `k8s/helm/fintech-wallet` con `component: helm-chart` y `release-type: helm`.

### 5.3. Hardening de `Containerfile`s y `.dockerignore`

#### Microservicios NestJS (`backend-nestjs/*/Containerfile`)
- **Stage `builder` (`docker.io/library/node:24.22.3-alpine3.24`):**
  - `ENV PNPM_HOME="/pnpm" PATH="/pnpm:$PATH" CI=true`
  - `RUN corepack enable && corepack prepare pnpm@10.12.1 --activate`
  - Copiar `package.json`, `pnpm-lock.yaml`, `pnpm-workspace.yaml` (si existe en el servicio) y `prisma/` antes del código fuente.
  - `RUN --mount=type=cache,id=pnpm-<servicio>,target=/pnpm/store pnpm install --frozen-lockfile --ignore-scripts`
  - `COPY . .` -> `RUN pnpm exec prisma generate && pnpm run build`
  - `RUN --mount=type=cache,id=pnpm-<servicio>,target=/pnpm/store CI=true pnpm prune --prod --ignore-scripts`
- **Stage `runner` (`docker.io/library/node:24.22.3-alpine3.24`):**
  - `RUN apk update && apk upgrade --no-cache && apk add --no-cache dumb-init`
  - Argumentos y variables de versión/entorno:
    ```dockerfile
    ARG APP_VERSION=1.0.0
    ARG GIT_SHA=unknown
    ARG BUILD_DATE=unknown
    ENV NODE_ENV=production \
        PORT=<puerto> \
        APP_VERSION=${APP_VERSION} \
        OTEL_SERVICE_VERSION=${APP_VERSION}
    ```
  - Etiquetas estándar OCI (`org.opencontainers.image.title`, `description`, `version`, `revision`, `created`, `source`, `licenses`).
  - Copiar con `--chown=node:node` (`package.json`, `node_modules`, `dist`, `prisma`; más `/tmp/statements` con `chown node:node` en `worker-service`).
  - `USER node`
  - `HEALTHCHECK --interval=30s --timeout=5s --start-period=25s --retries=3 CMD node -e "fetch('http://127.0.0.1:' + process.env.PORT + '/health/live').then(r => process.exit(r.ok ? 0 : 1)).catch(() => process.exit(1))"`
  - `ENTRYPOINT ["dumb-init", "--"]` y `CMD ["node", "dist/main"]`.

#### Frontend SPA (`frontend/Containerfile` y `frontend/nginx.conf`)
- **Stage `builder` (`docker.io/library/node:24.22.3-alpine3.24`):**
  - `corepack enable && corepack prepare pnpm@10.12.1 --activate`
  - `ARG APP_VERSION=1.0.0` y `ENV VITE_APP_VERSION=${APP_VERSION}` antes de `pnpm run build`.
  - `RUN --mount=type=cache,id=pnpm-frontend,target=/pnpm/store pnpm install --frozen-lockfile`
- **Stage `runner` (`docker.io/library/nginx:1.27-alpine` rootless en puerto `8080`):**
  - Ajustar `/etc/nginx/nginx.conf` (`pid /tmp/nginx.pid;`) y otorgar permisos a `nginx:nginx` sobre `/var/cache/nginx`, `/var/log/nginx`, `/etc/nginx/conf.d` y `/usr/share/nginx/html`.
  - Actualizar `frontend/nginx.conf` a `listen 8080;` añadiendo `location = /healthz { access_log off; return 200 "ok\n"; add_header Content-Type text/plain; }`.
  - Etiquetas OCI, `EXPOSE 8080`, `USER nginx`, y `HEALTHCHECK` usando `wget -qO- http://127.0.0.1:8080/healthz >/dev/null || exit 1` (`wget` de BusyBox ya viene incluido en `nginx:1.27-alpine`).
  - **Sincronización de puerto `8080`:**
    - `k8s/03-frontend.yaml` y `k8s/helm/fintech-wallet/templates/frontend.yaml`: `containerPort: 8080`, probes contra `/healthz` en puerto `8080`, `securityContext` non-root (`runAsNonRoot: true`, `runAsUser: 101`, `allowPrivilegeEscalation: false`, `capabilities.drop: ["ALL"]`), manteniendo `Service` externo intacto (`port: 80 -> targetPort: 8080`, `nodePort: 30000`).
    - `compose.yaml`: `ports: ["3000:8080"]`.

#### Paridad `.dockerignore`
- Crear `.dockerignore` en la raíz y en los 6 directorios de componentes (`frontend/.dockerignore` y `backend-nestjs/*/.dockerignore`) alineados con `.containerignore`.

### 5.4. Observabilidad de Versiones (OpenTelemetry)

1. **Backend (`backend-nestjs/*/src/infrastructure/telemetry/tracing.ts`):**
   - Leer dinámicamente `process.env.OTEL_SERVICE_VERSION || process.env.APP_VERSION || process.env.npm_package_version || '1.0.0'` para el atributo `'service.version'`.
   - Inyectar `OTEL_SERVICE_VERSION` en `k8s/02-microservices/*.yaml` (con `# x-release-please-version`) y en `k8s/helm/fintech-wallet/templates/*-service.yaml` (`value: {{ .Values.<svc>.image.tag | quote }}`).
2. **Frontend (`frontend/src/telemetry.js`):**
   - Añadir `'service.version': import.meta.env.VITE_APP_VERSION || '1.0.0'` al `Resource` de OpenTelemetry Web.

### 5.5. Parametrización del Helm Chart, Eliminación de `:latest` y ArgoCD

1. **`k8s/helm/fintech-wallet/templates/_helpers.tpl` y `values.yaml`:**
   - Helper `fintech.image` que soporta `repository`, `tag` (con fallback a `.Chart.AppVersion`) y `digest` opcional (`@sha256:...` cuando `digest` no está vacío), más `global.imagePullSecrets`.
   - Configurar en `values.yaml` los repositorios primarios en GHCR (`ghcr.io/bleidertcs/fintech-wallet/<servicio>`), `tag: "1.0.0"`, `digest: ""` y comentarios claros para cambiar al espejo Docker Hub (`docker.io/bleiderc/fintech-wallet-<servicio>`).
   - Eliminar `:latest` en dependencias externas:
     - `edoburu/pgbouncer:latest` -> versión fija verificada en `values.yaml`, `k8s/01-infrastructure.yaml` y `compose.yaml`.
     - `dpage/pgadmin4:latest` -> versión fija verificada en `k8s/13-pgadmin.yaml`.
2. **Manifiesto GitOps de ArgoCD (`k8s/argocd/application.yaml`):**
   - `Application` apuntando por defecto a `repoURL: https://github.com/bleidertcs/fintech-wallet.git`, `targetRevision: main`, `path: k8s/helm/fintech-wallet` (con ejemplo alternativo OCI `ghcr.io/bleidertcs/charts` documentado en el mismo manifiesto).

### 5.6. Flujo de Workflows en GitHub Actions

```mermaid
flowchart TD
    PR["Pull Request -> main / podman"] --> CI["ci.yml: Detect Changes"]
    PushPodman["Push -> podman"] --> CI
    CI --> Quality["Matrix: ESLint (warn) + Build + Unit Tests + Helm Lint"]
    Quality --> BuildCall["Reusable: _container-build.yml (linux/amd64)"]
    BuildCall -->|"PR (push=false)"| TrivyPR["Build Local Image + Trivy CRITICAL Gate + SARIF"]
    BuildCall -->|"podman (push=true)"| PreProdPush["Trivy Gate -> Push GHCR + Docker Hub (:podman, :sha-xxxxxxx)<br>+ SBOM/Provenance + Cosign OIDC Sign"]

    PushMain["Push -> main / workflow_dispatch"] --> RP["release-please.yml"]
    RP -->|"Commits convencionales"| OpenPR["Crea/Actualiza Release PR<br>(package.json + CHANGELOG + values.yaml + k8s/02-microservices/*.yaml + 03-frontend.yaml + Chart.yaml)"]
    RP -->|"releases_created=true o publish_baseline=true"| RelMatrix["Matriz Dinámica de Servicios a Publicar"]
    RelMatrix --> RelBuild["Reusable: _container-build.yml<br>(:X.Y.Z, :X.Y, :sha-xxxxxxx, :latest)"]
    RelBuild --> DualPub["Trivy Gate -> Push GHCR + Docker Hub<br>+ SBOM/Provenance + Cosign Sign by Digest"]
    RP -->|"helm-chart liberado o publish_baseline=true"| HelmOCI["Helm Lint + Package + Push oci://ghcr.io/bleidertcs/charts<br>+ Cosign Sign OCI Chart"]
```

**Orden seguro de escaneo y publicación en `_container-build.yml`:**
1. En PR (`push: false`): compila `load: true` en runner (`linux/amd64`) y ejecuta Trivy bloqueando CVEs `CRITICAL` con parche (`ignore-unfixed: true`) antes de dar verde al PR.
2. En publicación (`podman` o `main` release): primero compila con `load: true` (usando caché BuildKit GHA) y pasa el gate de **Trivy** *antes* de publicar a registros externos; una vez aprobado por Trivy, publica (reutilizando todas las capas cacheadas en segundos) hacia GHCR (y Docker Hub si existen secretos) con `provenance: mode=max` y `sbom: true`, captura el `digest` (`sha256:...`) devuelto por Buildx y lo firma con **Cosign Keyless OIDC** (`cosign sign --yes ghcr.io/bleidertcs/fintech-wallet/<servicio>@${DIGEST}`).

### 5.7. Alineación de Scripts Locales y Compose (`compose.yaml`, `deploy-k8s.ps1`, `deploy-k8s.sh`)

- **`compose.yaml`:** Define `image: ghcr.io/bleidertcs/fintech-wallet/<servicio>:${<SVC>_VERSION:-1.0.0}` + `build.args.APP_VERSION` en los 6 servicios y expone `frontend` en `"3000:8080"`.
- **`deploy-k8s.ps1` y `deploy-k8s.sh`:**
  - Leen automáticamente las versiones vigentes desde `.release-please-manifest.json`.
  - Compilan con `--build-arg APP_VERSION=<ver> --build-arg GIT_SHA=<sha>` etiquetando tanto `ghcr.io/bleidertcs/fintech-wallet/<servicio>:<ver>` como `docker.io/<HubUser>/fintech-wallet-<servicio>:<ver>`.
  - Aplican `kubectl apply -f k8s/02-microservices/` en lugar del antiguo archivo único.
  - Incorporan flag opcional `-SkipBuild` / `--skip-build` para desplegar directamente desde las imágenes publicadas por CI/CD.

---

## 6. Decisiones Delegadas al Implementador (Left to Builder)

1. Versiones exactas fijadas de Actions oficiales en `.github/workflows/*.yml` y tags estables exactos verificados para `edoburu/pgbouncer` y `dpage/pgadmin4`.
2. Detalles internos de scripting JSON (`jq` / Node) en `release-please.yml` para construir el JSON de matriz a partir de las salidas de `googleapis/release-please-action`.
3. Actualización concisa de las secciones de imágenes y CI/CD en `README.md` y `docs/helm.md`.
