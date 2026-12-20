# Especificación SDD (Spec-Driven Development): Paridad 1:1 del Motor Transaccional en Go

- **Fecha:** 2026-12-17
- **Estado:** Normativo (Gate previo obligatorio para `backend-go/user-service` y `backend-go/transaction-service`)
- **Alcance:** `transaction-service`, contratos S2S con `user-service` (`gRPC`), eventos Kafka hacia `notification-service` y `worker-service`, idempotencia en Redis/PostgreSQL y contratos JSON consumidos por `frontend/` y `scripts/*.ps1`.
- **Fuentes de Verdad Auditadas:**
  - `backend-nestjs/transaction-service/src/adapters/inbound/rest/transaction.controller.ts`
  - `backend-nestjs/transaction-service/src/application/commands/transfer-money.handler.ts`
  - `backend-nestjs/transaction-service/src/application/use-cases/transaction.use-cases.ts`
  - `backend-nestjs/transaction-service/src/adapters/outbound/redis/idempotency.service.ts`
  - `backend-nestjs/transaction-service/src/infrastructure/outbox/outbox.service.ts`
  - `backend-nestjs/transaction-service/src/adapters/outbound/kafka/kafka-producer.service.ts`
  - `backend-nestjs/user-service/src/application/use-cases/user.use-cases.ts`
  - `backend-nestjs/user-service/src/adapters/outbound/persistence/prisma-user.repository.ts`
  - `backend-nestjs/auth-service/src/adapters/outbound/http/user-profile-http.client.ts`
  - `frontend/src/pages/{Transfer,RequestMoney,History}.jsx` y `frontend/src/services/api.js`
  - `scripts/{test-services-integration,concurrency-test}.ps1`

---

## 1. Propósito y Regla SDD

Esta especificación congela el comportamiento observable exacto del motor de transacciones actual antes de escribir una sola línea de código en Go.

1. **Spec-First**: Todo handler HTTP, comando CQRS, repositorio GORM (`gorm.io/driver/postgres` con `PreferSimpleProtocol: true` para PgBouncer), adaptador Redis/Kafka y cliente/servidor gRPC en Go **MUST** implementarse contra los contratos y escenarios `GIVEN / WHEN / THEN` definidos en este documento.
2. **Separación Paridad vs. Evolución**: La migración de `transaction-service` a Go **MUST** completarse y verificarse primero con **paridad estricta 1:1** contra esta especificación. Cualquier capacidad nueva (QR dinámico single-use, conversión multi-moneda cruzada, recibos individuales PDF) se implementará en una fase posterior e independiente sin alterar los contratos base aquí descritos.

---

## 2. Invariantes Transversales Descubiertos en el Código Actual

Las siguientes palabras clave siguen RFC 2119 (`MUST`, `MUST NOT`, `SHOULD`).

### INV-01: Tipos Numéricos Exactos en JSON + Precisión Decimal Interna
- En el código interno Go, PostgreSQL (`DECIMAL(15,2)`) y Protobuf/gRPC, todo monto monetario **MUST** representarse y operarse con aritmética decimal exacta base-10 (`shopspring/decimal.Decimal`), jamás `float64`.
- En las respuestas HTTP JSON hacia el exterior (`TransferResponseDto`, `MoneyRequestDto`, `UserProfileDto`), los campos `id`, `fromUserId`, `toUserId`, `requesterId`, `targetId`, `amount`, `balance` y `dailyLimit` **MUST** serializarse como **`number` JSON** (ej. `1500.5`, no `"1500.50"`).
  - *Motivo verificable*: `History.jsx` y `RequestMoney.jsx` comparan IDs con igualdad estricta (`tx.fromUserId !== profile?.id`, `r.targetId === profile?.id`) e invocan `tx.amount?.toLocaleString('es-VE', { minimumFractionDigits: 2 })`, mientras `Transfer.jsx` evalúa `parseFloat(amount) > myProfile.balance`.

### INV-02: Prohibición de `null` en Listas JSON
- Todo endpoint que retorne un arreglo (`GET /transactions/user/:userId`, `GET /transactions/all`, `GET /transactions/requests/:userId`) **MUST** retornar `[]` (arreglo vacío inicializado con `make([]T, 0)`) cuando no existan registros, y **MUST NOT** serializar `null` (lo cual rompería `transactions.filter(...)` en `History.jsx`).

### INV-03: Estructura Estándar de Errores HTTP
- Toda respuesta de error (`4xx` / `5xx`) **MUST** devolver `Content-Type: application/json` con la estructura compatible con NestJS:
  ```json
  {
    "statusCode": 400,
    "message": "Saldo insuficiente (50.00 Bs.)",
    "error": "Bad Request"
  }
  ```
  - *Motivo verificable*: `Transfer.jsx` y `RequestMoney.jsx` muestran `err.response?.data?.message`.

### INV-04: Saldo Inicial y Moneda en Creación de Perfil (`auth-service` → `user-service`)
- Cuando `auth-service` registra un nuevo usuario e invoca `CreateUserProfile` en `user-service`, **MUST** enviar `initial_balance = "10000.00"` (si no se especifica otro), y `user-service` **MUST** asignar por defecto `daily_limit = 50000.00`, `currency = "VES"` y `name = trimmedName` (o el prefijo antes de `@` del email si `name` viene vacío).
  - *Motivo verificable*: `user-profile-http.client.ts` fija `balance: 10000.0`, `user.use-cases.ts` fija `dailyLimit: 50000` y `currency: 'VES'`, y tanto `scripts/test-services-integration.ps1` (`$profile.balance -ge 10000`) como `scripts/concurrency-test.ps1` (`10000 - $amount`) dependen de este invariante.

### INV-05: Validación Whitelist y Campos `null` / Alias de Entrada
- Los endpoints `POST` **MUST** rechazar con `400 Bad Request` campos JSON desconocidos fuera del DTO permitido (paridad con `ValidationPipe({ whitelist: true, forbidNonWhitelisted: true })` en `main.ts`).
- `POST /transactions/transfer` **MUST** aceptar los campos opcionales `sourceUserId` (alias si `fromUserId` no fue provisto), `targetUserId` (alias si `toUserId` no fue provisto), `description`, `idempotencyKey` y `qrIntentId` (agregado en PR #10 / `feat-004`).
- `POST /transactions/request` **MUST** aceptar `"message": null`, `"message": ""` o campo omitido (`RequestMoney.jsx` envía `message: message || null`). Si el mensaje es nulo o vacío, en respuesta JSON `message` se omite (`omitempty`) o se devuelve `null` sin error.

---

## 3. Contratos HTTP REST de `transaction-service`

Rutas expuestas directamente en el contenedor (`:3003`, K8s Service `:8083`) y a través de Traefik Ingress (`/transactions/*` y `/api/transactions/*` con `strip-api-prefix`).

### 3.1. Salud y Probes
| Método y Ruta | Código | Respuesta JSON | Notas |
| :--- | :---: | :--- | :--- |
| `GET /transactions/health` | `200` | `{ "status": "OK", "service": "transaction-service", "timestamp": "<RFC3339>" }` | Healthcheck de Ingress |
| `GET /health/live` | `200` | `{ "status": "ok", "service": "transaction-service", "version": "<ver>", "timestamp": "<RFC3339>" }` | Liveness sin tocar DB |
| `GET /health/ready` | `200` / `503` | `{ "status": "ok", "database": "connected", "service": "transaction-service", "version": "<ver>" }` | Ejecuta `SELECT 1` en `transactiondb` |
| `GET /health/startup` | `200` | `{ "status": "ok", "startupComplete": true, "service": "transaction-service", "version": "<ver>" }` | Startup probe K8s |

### 3.2. `POST /transactions/transfer` — Ejecutar Transferencia Idempotente (CQRS Command)

- **Headers opcionales**: `X-Idempotency-Key: <string>` (case-insensitive; tiene precedencia sobre `body.idempotencyKey`).
- **Request Body (`TransferRequestDto`)**:
  ```json
  {
    "fromUserId": 1,
    "toUserId": 2,
    "amount": 1500.5,
    "sourceUserId": 1,
    "targetUserId": 2,
    "description": "Pago opcional",
    "idempotencyKey": "clave-opcional",
    "qrIntentId": "uuid-opcional-qr-dinamico"
  }
  ```
  *(Requeridos: `fromUserId` o `sourceUserId`; `toUserId` o `targetUserId`; `amount > 0`)*.
- **Response Exitosa (`HTTP 200 OK` — NO `201`)**:
  ```json
  {
    "id": 101,
    "fromUserId": 1,
    "toUserId": 2,
    "amount": 1500.5,
    "status": "SUCCESS",
    "createdAt": "2026-12-17T13:00:00.000Z"
  }
  ```
- **Secuencia Normativa de Ejecución y Códigos de Error**:
  1. **Validación de entrada**:
     - `fromUserId <= 0` o `toUserId <= 0` o JSON inválido / campo desconocido → `400 Bad Request`.
     - `amount <= 0` → `400 Bad Request` (`"El monto debe ser positivo"`).
     - `fromUserId == toUserId` → `400 Bad Request` (`"No puedes realizar una transferencia a ti mismo"`).
  2. **Adquisición de Candado de Idempotencia** (solo cuando `finalKey != ""`):
     - Verificar si existe registro en `idempotency_records` con `UNIQUE (user_id = fromUserId, key = finalKey)`. Si existe → `400 Bad Request` (`"Solicitud duplicada procesada previamente"`).
     - Ejecutar en Redis `SET transaction:idempotency:<finalKey> "PROCESSING" EX 60 NX`.
     - Si `SET NX` no adquiere el candado (otra petición en vuelo o ya `PROCESSED`) → `400 Bad Request` (`"Solicitud duplicada procesada previamente"`).
     - Si Redis no está disponible (error de red), registrar warning y continuar apoyándose en la restricción `UNIQUE (user_id, key)` de PostgreSQL.
  3. **Verificación de Emisor (`gRPC UserService.GetUserById`)**:
     - Si `NotFound` → **liberar candado Redis** (`DEL transaction:idempotency:<finalKey>`) y retornar `404 Not Found` (`"Usuario origen id=<fromUserId> no encontrado"`).
     - Si `sender.Balance < amount` → **liberar candado Redis** y retornar `400 Bad Request` (`"Saldo insuficiente (<sender.Balance> Bs.)"`).
  4. **Verificación de Receptor (`gRPC UserService.GetUserById`)**:
     - Si `NotFound` → **liberar candado Redis** y retornar `404 Not Found` (`"Usuario destino id=<toUserId> no encontrado"`).
  4.5. **Validación y Consumo Atómico de QR Dinámico** (solo si se envió `qrIntentId`, paridad PR #10 / `feat-004`):
     - Consulta `transaction:qr-intent:<qrIntentId>` en Redis (si no existe o expiró → liberar lock de idempotencia y retornar `404 Not Found`: `"Código QR dinámico no encontrado, expirado o ya utilizado"`).
     - Valida `intent.recipientId == toUserId` (si no coincide → liberar lock y retornar `400 Bad Request`: `"El código QR no corresponde al destinatario indicado"`).
     - Si `intent.amount != nil`, valida igualdad exacta con `amount` usando `decimal.Decimal` (si no coincide → liberar lock y retornar `400 Bad Request`: `"El código QR exige un monto exacto de <intent.amount>"`).
     - Consume atómicamente con `GETDEL transaction:qr-intent:<qrIntentId>` (si otra petición lo consumió primero → liberar lock y retornar `400 Bad Request`: `"El código QR dinámico ya fue utilizado o ha expirado"`).
  5. **Débito Atómico de Emisor (`gRPC UserService.UpdateBalance(fromUserId, -amount)`)**:
     - `user-service` ejecuta `UPDATE user_profiles SET balance = balance - $1 WHERE id = $2 AND balance >= $1`.
     - Si `success == false` o código gRPC `FailedPrecondition` → **liberar candado Redis** y retornar `400 Bad Request` (`"Error débito: saldo insuficiente o falla concurrente"`).
  6. **Crédito de Receptor (`gRPC UserService.UpdateBalance(toUserId, +amount)`) + Compensación SAGA**:
     - Si `success == false` o error gRPC → ejecutar inmediatamente compensación SAGA `UserService.UpdateBalance(fromUserId, +amount)` (con hasta 3 reintentos con backoff corto si hay fallo transitorio de red), **liberar candado Redis** y retornar `400 Bad Request` (`"Error al acreditar cuenta de destino; transferencia revertida"`).
  7. **Persistencia Transaccional Local (`db.WithContext(ctx).Transaction(...)` en `transactiondb` con GORM)**:
     - En una única transacción SQL `BEGIN ... COMMIT`:
       - Insertar en `transactions` (`from_user_id`, `to_user_id`, `amount`, `status = 'SUCCESS'`) obteniendo `id` y `created_at`.
       - Insertar en `outbox_events` (`id = uuid`, `aggregate_type = 'Transaction'`, `aggregate_id = strconv.FormatInt(tx.ID, 10)`, `event_type = 'TRANSFER_COMPLETED'`, `payload`, `status = 'PENDING'`).
       - Si `finalKey != ""`: insertar en `idempotency_records` (`id = uuid`, `user_id = fromUserId`, `key = finalKey`, `request_hash = sha256(canonicalReq)`, `response = jsonResp`, `status = 'COMPLETED'`).
  8. **Confirmación de Idempotencia en Redis y Despacho Outbox**:
     - Si `finalKey != ""`: `SET transaction:idempotency:<finalKey> "PROCESSED" EX 86400` (24 horas).
     - Disparar señal no bloqueante al worker de Outbox para despacho inmediato a Kafka (`transfer_completed`) y responder `HTTP 200 OK`.

### 3.3. Consultas de Historial, Detalle por ID e Intenciones QR Dinámicas (PR #10 / `feat-004`)
- **`GET /transactions/user/:userId`** (`200 OK`):
  - Si `:userId` no es entero válido → `400 Bad Request`.
  - SQL: `SELECT id, from_user_id, to_user_id, amount, status, created_at FROM transactions WHERE from_user_id = $1 OR to_user_id = $1 ORDER BY created_at DESC`.
  - Retorna `TransferResponseDto[]` (`[]` si vacío).
- **`GET /transactions/all`** (`200 OK`):
  - SQL: `SELECT id, from_user_id, to_user_id, amount, status, created_at FROM transactions ORDER BY created_at DESC`.
  - Retorna `TransferResponseDto[]` (`[]` si vacío).
- **`GET /transactions/:id`** (`200 OK` / `404 Not Found`):
  - Consulta una transacción individual por ID y retorna `TransferResponseDto`.
- **`POST /transactions/qr-intent`** (`201 Created`):
  - Input (`CreateQrIntentDto`): `{ "recipientId": 2, "amount": 150, "currency": "VES", "description": "Cobro café", "ttlSeconds": 300 }` (`amount`, `currency`, `description`, `ttlSeconds` opcionales; `ttlSeconds` acotado entre `30` y `1800`, default `300`; `currency` default `"VES"`).
  - Persiste en Redis `SET transaction:qr-intent:<intentId> <json> EX <ttlSeconds>` (con fallback en memoria si Redis no responde) y retorna `QrIntentResponseDto` (`intentId`, `recipientId`, `amount?`, `currency`, `description?`, `singleUse: true`, `createdAt`, `expiresAt`).
- **`GET /transactions/qr-intent/:intentId`** (`200 OK` / `404 Not Found`):
  - Retorna `QrIntentResponseDto` si está activo y no expirado; de lo contrario `404 Not Found` (`"Código QR dinámico no encontrado, expirado o ya utilizado"`).

### 3.4. Solicitudes de Dinero (`MoneyRequest`)
- **`POST /transactions/request`** (`201 Created`):
  - Input: `{ "requesterId": 1, "targetId": 2, "amount": 500.0, "message": "Pago del almuerzo" | null }`.
  - Validaciones:
    - `amount <= 0` → `400 Bad Request`.
    - `requesterId == targetId` → `400 Bad Request` (`"No puedes solicitar dinero a ti mismo"`).
    - Verifica vía gRPC `GetUserById(requesterId)` y `GetUserById(targetId)` → `404 Not Found` si alguno no existe.
  - Inserta en `money_requests` con `status = 'PENDING'` y retorna `201 Created`:
    ```json
    {
      "id": 1,
      "requesterId": 1,
      "targetId": 2,
      "amount": 500,
      "message": "Pago del almuerzo",
      "status": "PENDING",
      "createdAt": "2026-12-17T13:05:00.000Z"
    }
    ```
- **`GET /transactions/requests/:userId`** (`200 OK`):
  - SQL: `SELECT id, requester_id, target_id, amount, message, status, created_at FROM money_requests WHERE requester_id = $1 OR target_id = $1 ORDER BY created_at DESC`.
  - Retorna `MoneyRequestDto[]` (`[]` si vacío).
- **`PUT /transactions/requests/:id/accept`** (`200 OK`):
  - Busca solicitud por `id`; si no existe → `404 Not Found` (`"Solicitud de dinero id=<id> no encontrada"`).
  - Si `status != 'PENDING'` → `400 Bad Request` (`"La solicitud de dinero ya ha sido procesada (<status>)"`).
  - Ejecuta el pipeline canónico de transferencia (Sección 3.2) con:
    - `fromUserId = request.targetId` (quien paga)
    - `toUserId = request.requesterId` (quien recibe)
    - `amount = request.amount`
  - **Solo si la transferencia finaliza en `SUCCESS`**, actualiza `UPDATE money_requests SET status = 'ACCEPTED' WHERE id = $1 AND status = 'PENDING'` y retorna `200 OK` con el `TransferResponseDto` generado. Si la transferencia falla (ej. saldo insuficiente del `targetId`), el estado de `money_requests` **MUST** permanecer en `PENDING`.
- **`PUT /transactions/requests/:id/reject`** (`200 OK`):
  - Busca solicitud por `id`; si no existe → `404 Not Found` (`"Solicitud de dinero id=<id> no encontrada"`).
  - Si `status != 'PENDING'` → `400 Bad Request` (`"La solicitud de dinero ya ha sido procesada (<status>)"`).
  - Actualiza `status = 'REJECTED'` y retorna `200 OK` con el `MoneyRequestDto` actualizado.

---

## 4. Contratos S2S gRPC y Mensajería Kafka (Coexistencia Strangler Fig)

### 4.1. Contrato gRPC `proto/user/v1/user.proto`
Corrige el problema detectado en NestJS donde `updateBalance` devolvía `{ success: false }` sin lanzar excepción y el cliente lo interpretaba como truthy:

```protobuf
syntax = "proto3";

package user.v1;

option go_package = "github.com/bleidertcs/fintech-wallet/backend-go/pkg/pb/user/v1;userv1";

service UserService {
  rpc GetUserById(GetUserByIdRequest) returns (UserProfileResponse);
  rpc GetUserByEmail(GetUserByEmailRequest) returns (UserProfileResponse);
  rpc CreateUserProfile(CreateUserProfileRequest) returns (UserProfileResponse);
  rpc UpdateBalance(UpdateBalanceRequest) returns (UpdateBalanceResponse);
}

message GetUserByIdRequest {
  int64 id = 1;
}

message GetUserByEmailRequest {
  string email = 1;
}

message CreateUserProfileRequest {
  string name = 1;
  string email = 2;
  string initial_balance = 3; // Default "10000.00" when empty
  string daily_limit = 4;     // Default "50000.00" when empty
  string currency = 5;        // Default "VES" when empty
}

message UpdateBalanceRequest {
  int64 id = 1;
  string delta_amount = 2;    // Signed base-10 decimal, e.g. "-100.00" or "100.00"
}

message UserProfileResponse {
  int64 id = 1;
  string name = 2;
  string email = 3;
  string balance = 4;
  string daily_limit = 5;
  string currency = 6;
}

message UpdateBalanceResponse {
  bool success = 1;
  string message = 2;
  UserProfileResponse profile = 3;
}
```
- Códigos de estado gRPC obligatorios en `user-service`:
  - Usuario no existe → `codes.NotFound`
  - Decimal malformado → `codes.InvalidArgument`
  - Saldo insuficiente (`balance + delta < 0`) → `codes.FailedPrecondition` (o `UpdateBalanceResponse{ success: false, message: "Saldo insuficiente" }`; el cliente Go **MUST** tratar ambos como fallo de débito).

### 4.2. Contrato Dual del Evento Kafka `transfer_completed` y Outbox Relay
- **Hallazgo de Auditoría**: En `backend-nestjs`, `notification-service` lee `parsed.data || parsed` (`fromUser`, `toUser`, `amount`), mientras que `worker-service` lee directamente de la raíz `eventData.fromUser` y `eventData.amount` sin abrir `data`.
- **Regla SDD de Compatibilidad Dual**: El mensaje publicado por `transaction-service` en el tópico `transfer_completed` (con `key = "<fromUserId>"`) **MUST** incluir el sobre `EventEnvelope` **y** espejar `transactionId`, `fromUser`, `toUser`, `amount` y `currency` en la raíz:
  ```json
  {
    "eventId": "550e8400-e29b-41d4-a716-446655440000",
    "eventType": "TransferCompletedV1",
    "version": 1,
    "occurredAt": "2026-12-17T13:00:00Z",
    "producer": "transaction-service",
    "correlationId": "7c9e6679-7425-40de-944b-e07fc1f90ae7",
    "transactionId": "101",
    "fromUser": 1,
    "toUser": 2,
    "amount": 1500.5,
    "currency": "VES",
    "data": {
      "transactionId": "101",
      "fromUser": 1,
      "toUser": 2,
      "amount": 1500.5,
      "currency": "VES"
    }
  }
  ```
- **Outbox Worker Concurrente**: Cada `3s` (y al recibir notificación post-commit), ejecuta dentro de una transacción corta:
  ```sql
  SELECT id, event_type, payload
  FROM outbox_events
  WHERE status IN ('PENDING', 'FAILED')
  ORDER BY created_at ASC
  LIMIT 20
  FOR UPDATE SKIP LOCKED;
  ```
  Publica en Kafka y actualiza `status = 'PUBLISHED', processed_at = NOW()`.

---

## 5. Matriz de Defectos Latentes Corregidos sin Romper Contratos

| # | Comportamiento en NestJS Auditado | Comportamiento Normativo SDD en Go | Impacto en Clientes Externos |
| :-: | :--- | :--- | :--- |
| 1 | `if (!debitSuccess)` / `if (!creditSuccess)` en `transfer-money.handler.ts` evaluaba un objeto `{ success: false }` como truthy. | Verificación explícita de `err != nil` (`codes.FailedPrecondition`) y `!resp.Success`, abortando antes de persistir `transactions`. | Mismo contrato `400 Bad Request`; elimina falsos positivos bajo contención SQL. |
| 2 | Si fallaba el débito o la acreditación SAGA, `transaction:idempotency:<key>` quedaba bloqueada 60s en `PROCESSING`. | `defer` condicional libera `transaction:idempotency:<key>` ante cualquier fallo previo al `COMMIT` de PostgreSQL. | Permite reintentar de inmediato una petición fallida sin esperar expiración de TTL. |
| 3 | `worker-service` registraba `fromUser=null, amount=0` cuando `kafka-producer` envolvía los campos solo dentro de `data`. | Sobre JSON dual en productor (`data` + campos raíz) y desempaquetado tolerante en consumidores Go. | `notification-service` y `worker-service` (NestJS o Go) reciben los datos exactos. |
| 4 | `acceptMoneyRequest` llamaba a `TransactionUseCases.transfer` (ruta distinta a `TransferMoneyCommandHandler`). | Unificación en un único caso de uso transaccional compartido por `POST /transactions/transfer` y `PUT /transactions/requests/:id/accept`. | 100% de consistencia en Outbox, validaciones y eventos Kafka. |

---

## 6. Escenarios de Aceptación Ejecutables (`GIVEN / WHEN / THEN`)

Todo PR que implemente `backend-go/transaction-service` **MUST** incluir tests automatizados (`_test.go` con `httptest`, `bufconn` y concurrencia `-race`) que cubran y aprueben los siguientes 15 escenarios:

1. **`SCN-TX-01` (Transferencia exitosa)**:
   - **GIVEN** usuario `1` con saldo `10000.00` y usuario `2` con saldo `10000.00`
   - **WHEN** `POST /transactions/transfer` con `{ "fromUserId": 1, "toUserId": 2, "amount": 250.75 }` y `X-Idempotency-Key: "k-1"`
   - **THEN** responde `200 OK` con `amount: 250.75` (`number`), `status: "SUCCESS"`; usuario `1` queda en `9749.25`, usuario `2` en `10250.75`; se crean filas en `transactions`, `outbox_events` (`PUBLISHED`) e `idempotency_records`; Redis contiene `transaction:idempotency:k-1 = "PROCESSED"` y Kafka recibe `TransferCompletedV1` dual.

2. **`SCN-TX-02` (Idempotencia secuencial)**:
   - **GIVEN** `SCN-TX-01` ya completado con `X-Idempotency-Key: "k-1"`
   - **WHEN** se reenvía `POST /transactions/transfer` con `X-Idempotency-Key: "k-1"`
   - **THEN** responde `400 Bad Request` (`"Solicitud duplicada procesada previamente"`) y los saldos permanecen en `9749.25` y `10250.75`.

3. **`SCN-TX-03` (Idempotencia concurrente — Paridad `concurrency-test.ps1`)**:
   - **GIVEN** usuario `1` con saldo `10000.00` y `10` goroutines disparando simultáneamente `POST /transactions/transfer` (`amount: 100.0`) con la misma `X-Idempotency-Key: "k-race"`
   - **WHEN** finalizan las 10 peticiones bajo `go test -race`
   - **THEN** exactamente **1** petición responde `200 OK`, **9** responden `400 Bad Request`, y el saldo final del usuario `1` es exactamente `9900.00`.

4. **`SCN-TX-04` (Idempotencia vía Body Fallback y Alias de Usuario)**:
   - **GIVEN** petición sin header `X-Idempotency-Key` pero con `{ "sourceUserId": 1, "targetUserId": 2, "amount": 50, "idempotencyKey": "k-body" }`
   - **WHEN** se ejecuta dos veces consecutivas
   - **THEN** la primera responde `200 OK` (`fromUserId: 1`, `toUserId: 2`) y la segunda responde `400 Bad Request`.

5. **`SCN-TX-05` (Rechazo de auto-transferencia)**:
   - **GIVEN** `{ "fromUserId": 1, "toUserId": 1, "amount": 100 }`
   - **WHEN** `POST /transactions/transfer`
   - **THEN** responde `400 Bad Request` con `message: "No puedes realizar una transferencia a ti mismo"` sin llamar a `user-service`.

6. **`SCN-TX-06` (Validación de monto positivo y campos no permitidos)**:
   - **GIVEN** `amount: 0` o `amount: -10` o un campo extra `"hack": true`
   - **WHEN** `POST /transactions/transfer`
   - **THEN** responde `400 Bad Request`.

7. **`SCN-TX-07` (Emisor o receptor inexistente libera clave de idempotencia)**:
   - **GIVEN** `fromUserId: 9999` (inexistente) y `X-Idempotency-Key: "k-404"`
   - **WHEN** `POST /transactions/transfer`
   - **THEN** responde `404 Not Found` y la clave `transaction:idempotency:k-404` no queda retenida en Redis.

8. **`SCN-TX-08` (Saldo insuficiente en pre-chequeo o débito atómico)**:
   - **GIVEN** usuario `1` con saldo `40.00` intentando transferir `100.00` con `X-Idempotency-Key: "k-insuf"`
   - **WHEN** `POST /transactions/transfer`
   - **THEN** responde `400 Bad Request` con `"Saldo insuficiente..."`, no persiste fila en `transactions` y libera `transaction:idempotency:k-insuf`.

9. **`SCN-TX-09` (Fallo de acreditación en receptor dispara compensación SAGA)**:
   - **GIVEN** usuario `1` con saldo `1000.00`, el débito `-200.00` tiene éxito pero `UpdateBalance(toUserId, +200.00)` falla en `user-service`
   - **WHEN** `POST /transactions/transfer`
   - **THEN** `transaction-service` invoca `UpdateBalance(1, +200.00)`, restaura el saldo del usuario `1` a `1000.00`, no inserta transacción `SUCCESS`, libera el lock Redis y responde `400 Bad Request` (`"Error al acreditar cuenta de destino; transferencia revertida"`).

10. **`SCN-TX-10` (Historial vacío y poblado ordenado descendente)**:
    - **GIVEN** usuario `3` sin transacciones y usuario `1` con 2 transacciones (`t1` antes que `t2`)
    - **WHEN** `GET /transactions/user/3` y `GET /transactions/user/1`
    - **THEN** usuario `3` recibe exactamente `[]` (`200 OK`) y usuario `1` recibe `[t2, t1]` (`200 OK`).

11. **`SCN-MR-01` (Creación de solicitud de dinero con `message: null` y con texto)**:
    - **GIVEN** usuarios `1` y `2` existentes
    - **WHEN** `POST /transactions/request` con `{ "requesterId": 1, "targetId": 2, "amount": 300, "message": null }`
    - **THEN** responde `201 Created` con `status: "PENDING"` y `amount: 300`.

12. **`SCN-MR-02` (Rechazo de auto-solicitud o usuario inexistente)**:
    - **GIVEN** `requesterId == targetId` (caso A) o `targetId: 9999` inexistente (caso B)
    - **WHEN** `POST /transactions/request`
    - **THEN** caso A responde `400 Bad Request` y caso B responde `404 Not Found`.

13. **`SCN-MR-03` (Aceptación de solicitud ejecuta transferencia inversa `targetId → requesterId`)**:
    - **GIVEN** solicitud `#5` `PENDING` donde `requesterId = 1`, `targetId = 2`, `amount = 400.00`, ambos con saldo `1000.00`
    - **WHEN** `PUT /transactions/requests/5/accept`
    - **THEN** responde `200 OK` con `TransferResponseDto` (`fromUserId: 2`, `toUserId: 1`, `amount: 400`); saldo de usuario `2` baja a `600.00`, saldo de usuario `1` sube a `1400.00`; solicitud `#5` pasa a `ACCEPTED` y se publica `transfer_completed` en Kafka.

14. **`SCN-MR-04` (Aceptación fallida por saldo insuficiente conserva estado `PENDING`)**:
    - **GIVEN** solicitud `#6` `PENDING` por `5000.00` y `targetId = 2` solo tiene `100.00`
    - **WHEN** `PUT /transactions/requests/6/accept`
    - **THEN** responde `400 Bad Request` y la solicitud `#6` permanece en estado `PENDING`.

15. **`SCN-MR-05` (Rechazo de solicitud e inmutabilidad de estados terminales)**:
    - **GIVEN** solicitud `#7` `PENDING`
    - **WHEN** `PUT /transactions/requests/7/reject` seguido de `PUT /transactions/requests/7/accept`
    - **THEN** la primera llamada responde `200 OK` con `status: "REJECTED"` y la segunda responde `400 Bad Request` (`"La solicitud de dinero ya ha sido procesada (REJECTED)"`).

16. **`SCN-TX-11` (Consulta de transacción por ID — PR #10)**:
    - **GIVEN** transacción `#101` existente y `#9999` inexistente
    - **WHEN** `GET /transactions/101` y `GET /transactions/9999`
    - **THEN** `#101` responde `200 OK` con `TransferResponseDto` y `#9999` responde `404 Not Found`.

17. **`SCN-QR-01` (Creación y consulta de QR dinámico single-use — PR #10)**:
    - **GIVEN** solicitud `POST /transactions/qr-intent` con `{ "recipientId": 2, "amount": 150, "ttlSeconds": 300 }`
    - **WHEN** se consulta `GET /transactions/qr-intent/<intentId>`
    - **THEN** `POST` responde `201 Created` (`singleUse: true`, `currency: "VES"`) y `GET` responde `200 OK` con el mismo payload.

18. **`SCN-QR-02` (Consumo único atómico vía `POST /transactions/transfer` con `qrIntentId`)**:
    - **GIVEN** QR dinámico activo para `recipientId: 2`, `amount: 150`
    - **WHEN** se ejecuta `POST /transactions/transfer` dos veces con el mismo `qrIntentId`
    - **THEN** la primera responde `200 OK` consumiendo el QR con `GETDEL`, y la segunda responde `400 Bad Request` / `404 Not Found` sin volver a debitar.

19. **`SCN-QR-03` (Validación de destinatario y monto exacto en QR dinámico)**:
    - **GIVEN** QR dinámico para `recipientId: 2` y `amount: 150`
    - **WHEN** se intenta transferir a `toUserId: 3` o por `amount: 200` con ese `qrIntentId`
    - **THEN** responde `400 Bad Request` y no consume el QR ni debita saldo.
