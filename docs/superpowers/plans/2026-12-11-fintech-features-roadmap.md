# Plan de Roadmap: Siguientes Mejoras y Funcionalidades (`feat` / `fix` / `perf`)

> **Contexto:** Diseñado para ejecutarse sobre `main` después de integrar la línea base `1.0.0`, aprovechando el versionado SemVer independiente por componente de **Release Please**. Cada fase produce un PR independiente con *Conventional Commits* (`fix:`, `perf:`, `feat:`) para validar y publicar únicamente los servicios modificados.

---

## Fase 1 — Limpieza Técnica y Rendimiento (`fix` / `perf` → `1.0.1`)

### Tarea 1.1: Completar dependencias ESLint en `transaction-service` y `notification-service`
- **Tipo de commit:** `fix(deps): add missing eslint devDependencies in transaction and notification services`
- **Archivos:**
  - `backend-nestjs/transaction-service/package.json` + `pnpm-lock.yaml`
  - `backend-nestjs/notification-service/package.json` + `pnpm-lock.yaml`
- **Pasos:**
  - [x] Instalar `@eslint/js`, `typescript-eslint`, `eslint`, `prettier`, `eslint-config-prettier`, `eslint-plugin-prettier` y `globals`.
  - [ ] Ejecutar `pnpm exec eslint "{src,test}/**/*.ts"` en ambos servicios y corregir errores reportados.
  - [x] Verificar `nest build` y `jest --runInBand`.

### Tarea 1.2: Limpiar anotaciones ESLint y activar code-splitting en `frontend`
- **Tipo de commit:** `perf(frontend): lazy load page routes and fix eslint hook warnings`
- **Archivos:**
  - `frontend/src/App.jsx`, `frontend/src/pages/Favorites.jsx`, `frontend/src/components/layout/Sidebar.jsx`, `frontend/src/context/ThemeContext.jsx`, y páginas con `useEffect` / `catch (err)`.
- **Pasos:**
  - [ ] Convertir imports de páginas en `App.jsx` a `React.lazy()` con `<Suspense>` para reducir el chunk inicial (`1.99 MB` -> `<500 kB`).
  - [x] Limpiar variables sin usar (`myProfile`, `Icon`, `err` -> `catch`) y separar constantes/hooks de `ThemeContext.jsx`.
  - [x] Verificar `pnpm run lint` (`0` warnings/errors) y `pnpm run build`.
  - [ ] Una vez limpios los 6 servicios, quitar `continue-on-error: true` del paso `Lint` en `.github/workflows/ci.yml` (`ci: enforce blocking eslint gate`).

---

## Fase 2 — Seguridad de Identidad y Sesiones (`feat(auth-service)` → `1.1.0`)

### Tarea 2.1: Bloqueo temporal y alerta por intentos fallidos de Login / 2FA
- **Tipo de commit:** `feat(auth-service): add redis brute-force lockout and security alert events`
- **Pasos (TDD):**
  - [ ] Escribir tests unitarios en `auth.use-cases.spec.ts` para bloqueo tras 5 intentos fallidos en 15 min (`auth:attempts:<email>` en Redis) y liberación al login exitoso.
  - [ ] Implementar contador incremental en Redis con TTL `900s` y respuesta `HTTP 429 Too Many Requests` en `AuthUseCases`.
  - [ ] Publicar evento Kafka `auth_security_alert` consumido por `notification-service` para enviar correo preventivo al usuario.

### Tarea 2.2: Gestión de sesiones activas ("Cerrar sesión en todos los dispositivos")
- **Tipo de commit:** `feat(auth-service,frontend): add active sessions listing and global revocation`
- **Pasos (TDD):**
  - [ ] Registrar `jti`, IP, `User-Agent` y timestamp en Redis (`auth:sessions:<userId>`) al emitir JWT.
  - [ ] Exponer `GET /auth/sessions` y `DELETE /auth/sessions` en `AuthController`.
  - [ ] Agregar sección "Sesiones Activas" en `frontend/src/pages/Profile.jsx`.

---

## Fase 3 — Confiabilidad Transaccional y Pagos (`feat(transaction-service,worker-service)` → `1.1.0`)

### Tarea 3.1: Outbox Poller Worker en `transaction-service`
- **Tipo de commit:** `feat(transaction-service): add background outbox poller for at-least-once Kafka delivery`
- **Pasos (TDD):**
  - [ ] Escribir test unitario para `OutboxPollerService` procesando registros `PENDING` y marcándolos `PUBLISHED` (con backoff ante caída de Kafka).
  - [ ] Implementar poller con `@nestjs/schedule` y `SELECT ... FOR UPDATE SKIP LOCKED` para soportar múltiples réplicas (HPA).

### Tarea 3.2: QR de cobro dinámico de un solo uso y Recibo PDF individual
- **Tipo de commit:** `feat(transaction-service,worker-service,frontend): add dynamic single-use QR payments and transfer PDF receipts`
- **Pasos (TDD):**
  - [ ] `transaction-service`: endpoint `POST /transactions/qr-intent` generando token en Redis (`TTL 300s`) con monto/moneda fijos y consumo atómico al transferir.
  - [ ] `worker-service`: endpoint `GET /worker/receipts/:transactionId/pdf` reutilizando `PDFKit` para comprobante individual con código de verificación.
  - [ ] `frontend`: integrar QR dinámico en `QRPage.jsx` y botón "Descargar Comprobante" en `History.jsx`.

---

## Fase 4 — Transferencias Multi-Moneda y Alertas de Límite (`feat(user-service,transaction-service)` → `1.2.0`)

- **Tipo de commit:** `feat(user-service,transaction-service): support cross-currency transfers and daily limit threshold alerts`
- **Alcance:**
  - [ ] Conversión automática entre cuentas de distinta moneda (`VES`, `USD`, `EUR`, `ARS`) registrando `exchangeRate` y `targetAmount` en `transactiondb`.
  - [ ] Notificación preventiva vía Kafka cuando el gasto diario supere el `80%` del `daily_limit` del usuario.
