# Catálogo de Patrones de Diseño en Microservicios Implementados en el Código 🏛️

Este documento cataloga y explica en detalle los **patrones de diseño de microservicios y arquitectura distribuida** implementados activamente en la plataforma **FinTech Wallet**. Cada patrón incluye su problema de fondo, solución arquitectónica, código fuente de referencia y consideraciones de diseño.

---

## 📑 Índice de Patrones

1. [Arquitectura y Descomposición](#1-arquitectura-y-descomposición)
   - [1.1 Arquitectura Hexagonal (Ports & Adapters)](#11-arquitectura-hexagonal-ports--adapters)
   - [1.2 Database-per-Service (Segregación de Datos)](#12-database-per-service-segregación-de-datos)
   - [1.3 Domain-Driven Design (DDD: Entidades, Value Objects y Agregados)](#13-domain-driven-design-ddd)
2. [Gestión de Datos y Transaccionalidad Distribuida](#2-gestión-de-datos-y-transaccionalidad-distribuida)
   - [2.1 Transactional Outbox Pattern](#21-transactional-outbox-pattern)
   - [2.2 CQRS (Command Query Responsibility Segregation)](#22-cqrs-command-query-responsibility-segregation)
   - [2.3 Saga Pattern (Compensating Transactions)](#23-saga-pattern-compensating-transactions)
   - [2.4 Idempotency Key & Distributed Locking con Redis](#24-idempotency-key--distributed-locking-con-redis)
3. [Comunicación y Mensajería](#3-comunicación-y-mensajería)
   - [3.1 Event-Driven Architecture (EDA) & Pub/Sub con Kafka](#31-event-driven-architecture-eda--pubsub-con-kafka)
   - [3.2 Event Envelope Pattern](#32-event-envelope-pattern)
   - [3.3 Type-Safe S2S RPC (tRPC sobre HTTP Batching)](#33-type-safe-s2s-rpc-trpc-sobre-http-batching)
   - [3.4 API Gateway & Edge Routing con Traefik](#34-api-gateway--edge-routing-con-traefik)
4. [Resiliencia y Tolerancia a Fallos](#4-resiliencia-y-tolerancia-a-fallos)
   - [4.1 Dead Letter Queue (DLQ) & Poison Pill Handling](#41-dead-letter-queue-dlq--poison-pill-handling)
   - [4.2 Idempotent Consumer & Deduplication Window](#42-idempotent-consumer--deduplication-window)
   - [4.3 Retry with Exponential Backoff](#43-retry-with-exponential-backoff)
   - [4.4 Token Blacklist & Distributed Cache-Aside](#44-token-blacklist--distributed-cache-aside)
5. [Observabilidad Distribuida](#5-observabilidad-distribuida)
   - [5.1 Distributed Tracing & Context Propagation (W3C / OTel)](#51-distributed-tracing--context-propagation-w3c--otel)
   - [5.2 Correlated Structured Logging (Winston + TraceID)](#52-correlated-structured-logging-winston--traceid)
6. [Matriz de Trazabilidad: Patrón vs Archivos de Código](#6-matriz-de-trazabilidad-patrón-vs-archivos-de-código)

---

## 1. Arquitectura y Descomposición

### 1.1 Arquitectura Hexagonal (Ports & Adapters)

* **Problema que resuelve**: Evita el acoplamiento directo entre las reglas de negocio de la billetera y los frameworks (NestJS, Express), bases de datos (Prisma, PostgreSQL) o brokers de mensajería (Kafka).
* **Solución**: El núcleo de la aplicación (dominio y casos de uso) no depende de detalles de infraestructura. La comunicación se realiza estrictamente a través de **Puertos (Interfaces)** e implementaciones concretas llamadas **Adaptadores**.
* **Implementación en el Código**:
  * **Inbound Ports**: `IUserServicePort`, `AuthServicePort`, `TransactionServicePort`.
  * **Inbound Adapters**: Controladores REST (`UserController`), Routers tRPC (`UserTrpcRouter`), Consumidores Kafka (`KafkaConsumerService`).
  * **Outbound Ports**: `TransactionRepositoryPort`, `UserServiceClientPort`, `UserProfileClientPort`.
  * **Outbound Adapters**: Repositorios Prisma (`PrismaTransactionRepository`), Clientes tRPC (`UserServiceTrpcAdapter`), Clientes Redis (`IdempotencyService`), Productores Kafka (`KafkaProducerService`).

```mermaid
graph LR
    subgraph InboundAdapters ["Adaptadores de Entrada"]
        REST["REST Controller"]
        tRPC["tRPC Router"]
        KafkaIn["Kafka Consumer"]
    end

    subgraph InboundPorts ["Puertos de Entrada"]
        IPort["TransactionServicePort<br>(Interface)"]
    end

    subgraph ApplicationDomain ["Capa de Aplicación y Dominio"]
        UseCase["TransactionUseCases / Handlers"]
        Domain["Entities & Value Objects"]
    end

    subgraph OutboundPorts ["Puertos de Salida"]
        OPort["TransactionRepositoryPort<br>(Interface)"]
    end

    subgraph OutboundAdapters ["Adaptadores de Salida"]
        Prisma["Prisma Postgres"]
        Redis["Redis Adapter"]
        KafkaOut["Kafka Producer"]
    end

    REST --> IPort
    tRPC --> IPort
    KafkaIn --> IPort
    IPort --> UseCase
    UseCase --> Domain
    UseCase --> OPort
    OPort --> Prisma
    OPort --> Redis
    OPort --> KafkaOut
```

* **Archivos representativos**:
  * `backend-nestjs/user-service/src/domain/ports/inbound/user.service.port.ts`
  * `backend-nestjs/user-service/src/adapters/inbound/trpc/user-trpc.router.ts`
  * `backend-nestjs/transaction-service/src/domain/ports/outbound/transaction-repository.port.ts`
  * `backend-nestjs/transaction-service/src/adapters/outbound/persistence/prisma-transaction.repository.ts`

---

### 1.2 Database-per-Service (Segregación de Datos)

* **Problema que resuelve**: Bases de datos compartidas generan acoplamiento de esquemas, bloqueos cruzados en alta concurrencia y despliegues dependientes entre equipos.
* **Solución**: Cada microservicio administra su propio esquema y ciclo de vida de persistencia relacional en PostgreSQL 16:
  * `authdb`: Autenticación, usuarios, credenciales, 2FA.
  * `userdb`: Perfiles, saldos, límites diarios, KYC.
  * `transactiondb`: Transferencias, solicitudes de dinero (`money_requests`), outbox events, registros de idempotencia.
  * `notificationdb`: Historial de notificaciones y alertas enviadas.
  * `workerdb`: Auditoría transaccional y métricas de procesamiento asíncrono.
* **Manejo de Conexiones**: El tráfico de base de datos de los servicios core atraviesa **PgBouncer** (`pgbouncer-core:6432`) en modo `transaction pooling` para amortiguar hasta miles de conexiones simultáneas.

---

### 1.3 Domain-Driven Design (DDD)

* **Problema que resuelve**: Lógica anémica y tipos primitivos ("primitive obsession") que causan bugs de validación en operaciones financieras (como transferencias con montos negativos o a uno mismo).
* **Solución**: Encapsulación del negocio en **Value Objects inmutables**, **Entidades** y **Eventos de Dominio**.
* **Implementación en el Código**:
  * **Value Objects**:
    * `Money`: Encapsula reglas de divisas, redondeo a 2 decimales y previene valores menores o iguales a cero.
    * `UserId`: Valida que los identificadores de usuario sean numéricos positivos enteros.
  * **Regla de Dominio**: El emisor no puede ser igual al receptor (`senderId.equals(receiverId)` lanza `BadRequestException`).
  * **Domain Events**: `TransferCompletedEvent`, `MoneyRequestedEvent`.
* **Archivos representativos**:
  * `backend-nestjs/transaction-service/src/domain/value-objects/money.vo.ts`
  * `backend-nestjs/transaction-service/src/domain/value-objects/user-id.vo.ts`
  * `backend-nestjs/transaction-service/src/domain/entities/transaction.entity.ts`

---

## 2. Gestión de Datos y Transaccionalidad Distribuida

### 2.1 Transactional Outbox Pattern

* **Problema que resuelve (Dual-Write)**: Cuando un servicio debe actualizar la base de datos y publicar un evento en Kafka, hacerlo en pasos separados causa inconsistencias si el broker falla o el proceso muere entre ambas operaciones.
* **Solución**: La transacción de negocio y el evento de integración se insertan de forma atómica en la base de datos dentro de la misma transacción ACID (`prisma.$transaction`). Un proceso poller en background (`OutboxPublisherService`) lee los eventos en estado `PENDING`, los publica en Kafka y los marca como `PUBLISHED`.
* **Garantía**: Entrega **At-Least-Once** (al menos una vez).

```mermaid
sequenceDiagram
    autonumber
    actor Client as Cliente HTTP
    participant TxHandler as TransferMoneyHandler
    participant DB as PostgreSQL (transactiondb)
    participant OutboxPoller as OutboxPublisherService
    participant Kafka as Apache Kafka

    Client->>TxHandler: POST /transactions (Transferencia)
    activate TxHandler
    Note over TxHandler,DB: Transacción Atómica ACID (Prisma)
    TxHandler->>DB: INSERT INTO transactions (...)
    TxHandler->>DB: INSERT INTO outbox_events (status: 'PENDING', payload: {...})
    DB-->>TxHandler: Commit Exitoso
    TxHandler-->>Client: 201 Created (Transferencia Exitosa)
    deactivate TxHandler

    loop Polling cada 3 segundos
        OutboxPoller->>DB: SELECT * FROM outbox_events WHERE status = 'PENDING'
        DB-->>OutboxPoller: Lista de eventos pendientes
        OutboxPoller->>Kafka: send(topic: 'transfer_completed', message: payload)
        Kafka-->>OutboxPoller: ACK
        OutboxPoller->>DB: UPDATE outbox_events SET status = 'PUBLISHED'
    end
```

* **Archivos representativos**:
  * `backend-nestjs/transaction-service/src/infrastructure/outbox/outbox.service.ts`
  * `backend-nestjs/transaction-service/src/infrastructure/outbox/outbox-publisher.service.ts`
  * `backend-nestjs/transaction-service/prisma/schema.prisma` (Modelo `OutboxEvent`)

---

### 2.2 CQRS (Command Query Responsibility Segregation)

* **Problema que resuelve**: Mezclar la lógica pesada de validación, bloqueos de concurrencia y transaccionalidad con consultas de lectura simples degrada el rendimiento y ensucia el código.
* **Solución**: Separación explícita entre los modelos de **Escritura (Commands)** y los modelos de **Lectura (Queries)**:
  * **Commands**: Modifican estado, usan candados distribuidos, debitan saldos, persisten en outbox y emiten eventos:
    * `TransferMoneyCommand` / `TransferMoneyCommandHandler`
    * `RequestMoneyCommand` / `RequestMoneyCommandHandler`
    * `ProcessMoneyRequestCommand` / `ProcessMoneyRequestCommandHandler`
  * **Queries**: Solo leen datos de forma optimizada sin efectos secundarios:
    * `GetTransactionHistoryQuery` / `GetTransactionHistoryQueryHandler`
* **Archivos representativos**:
  * `backend-nestjs/transaction-service/src/application/commands/transfer-money.command.ts`
  * `backend-nestjs/transaction-service/src/application/commands/transfer-money.handler.ts`
  * `backend-nestjs/transaction-service/src/application/queries/get-transaction-history.query.ts`
  * `backend-nestjs/transaction-service/src/application/queries/get-transaction-history.handler.ts`

---

### 2.3 Saga Pattern (Compensating Transactions)

* **Problema que resuelve**: En transferencias entre dos usuarios gestionadas por microservicios distintos, si el débito del emisor es exitoso pero la acreditación del receptor falla, el dinero queda en el limbo.
* **Solución**: Orquestación transaccional con **Transacción Compensatoria**. Si la segunda operación falla, el orquestador revierte automáticamente el primer débito:

```typescript
// Fragmento de transfer-money.handler.ts:
// 1. Débito Atómico en Cuenta Origen vía tRPC
const debitSuccess = await this.userServiceClient.updateBalance(senderId.toNumber(), -money.amount);
if (!debitSuccess) {
  throw new BadRequestException('Error débito: saldo insuficiente o falla concurrente');
}

// 2. Acreditación en Cuenta Destino
const creditSuccess = await this.userServiceClient.updateBalance(receiverId.toNumber(), money.amount);
if (!creditSuccess) {
  // COMPENSACIÓN SAGA: Se devuelve el saldo debitado al emisor
  await this.userServiceClient.updateBalance(senderId.toNumber(), money.amount);
  throw new BadRequestException('Error al acreditar cuenta de destino; transferencia revertida');
}
```

* **Archivos representativos**:
  * `backend-nestjs/transaction-service/src/application/commands/transfer-money.handler.ts` (líneas 69-82)

---

### 2.4 Idempotency Key & Distributed Locking con Redis

* **Problema que resuelve**: Doble clic del usuario en la UI, reintentos de red del cliente o peticiones concurrentes pueden generar cobros duplicados.
* **Solución**: El cliente envía el encabezado `X-Idempotency-Key` (UUID). El servicio ejecuta una estrategia de doble validación con Redis y PostgreSQL:
  1. **Candado Distribuido**: Ejecuta `SET transaction:idempotency:<key> NX EX 60` en Redis. Si la clave ya existía, rechaza con HTTP 400/409.
  2. **Persistencia y TTL**: Al finalizar con éxito, se registra en PostgreSQL (`idempotency_records`) y en Redis con TTL de 24 horas.

```mermaid
graph TD
    Request["Cliente HTTP envía X-Idempotency-Key"] --> CheckLock{"¿Candado Redis NX disponible?"}
    CheckLock -- No --> Reject["400 Bad Request: Petición duplicada o en proceso"]
    CheckLock -- Sí --> CheckDB{"¿Existe en idempotency_records?"}
    CheckDB -- Sí --> Reject
    CheckDB -- No --> ExecTx["Ejecuta transferencia en PostgreSQL"]
    ExecTx -- Exitoso --> SaveKey["Registra Key con TTL 24h en Redis & DB"]
    ExecTx -- Fallido --> ReleaseLock["Libera clave en Redis"]
```

* **Archivos representativos**:
  * `backend-nestjs/transaction-service/src/adapters/outbound/redis/idempotency.service.ts`
  * `backend-nestjs/transaction-service/src/adapters/inbound/rest/transaction.controller.ts`

---

## 3. Comunicación y Mensajería

### 3.1 Event-Driven Architecture (EDA) & Pub/Sub con Kafka

* **Problema que resuelve**: El envío de notificaciones y la generación de auditorías no deben ralentizar ni bloquear la respuesta síncrona de la transferencia bancaria.
* **Solución**: Publicación de eventos en **Apache Kafka (KRaft)** consumidos en paralelo por múltiples microservicios con grupos de consumidores independientes:
  * **Tópico**: `transfer_completed` (`fintech.transaction.transfer.completed.v1`).
  * **Consumidores**:
    * `notification-service` (`groupId: notification-group`): Envía correos de confirmación.
    * `worker-service` (`groupId: worker-group`): Registra en tabla `audit_logs` de auditoría.

---

### 3.2 Event Envelope Pattern

* **Problema que resuelve**: La falta de una estructura estándar en los mensajes genera inconsistencias en los consumidores y complica la trazabilidad y la deserialización.
* **Solución**: Todos los eventos se empaquetan en un "sobre" estándar con metadatos de enrutamiento y payload tipado:

```json
{
  "eventId": "b3e0c4fa-9f88-466d-a120-72cb6588d901",
  "eventType": "TRANSFER_COMPLETED",
  "aggregateType": "Transaction",
  "aggregateId": "104",
  "timestamp": "2026-09-16T12:00:00.000Z",
  "data": {
    "transactionId": "104",
    "fromUser": 1,
    "toUser": 2,
    "amount": 1500.50
  }
}
```

* **Archivos representativos**:
  * `backend-nestjs/worker-service/src/domain/entities/transfer-event.dto.ts`
  * `docs/kafka.md` (Sección 3: Esquema del Event Envelope)

---

### 3.3 Type-Safe S2S RPC (tRPC sobre HTTP Batching)

* **Problema que resuelve**: Peticiones internas REST entre microservicios con URLs manuales son propensas a errores tipográficos y desalineación de contratos.
* **Solución**: Invocación RPC con **tRPC**, validación de esquemas Zod en servidor y tipado TypeScript de extremo a extremo sin archivos `.proto` ni pasos de compilación complejos.
* **Archivos representativos**:
  * Servidor: `backend-nestjs/user-service/src/adapters/inbound/trpc/user-trpc.router.ts`
  * Clientes: `backend-nestjs/transaction-service/src/adapters/outbound/trpc/user-service.trpc-adapter.ts`
  * Documentación completa: `docs/trpc.md`

---

### 3.4 API Gateway & Edge Routing con Traefik

* **Problema que resuelve**: Los clientes web no deben conocer los puertos internos de 5 microservicios ni lidiar con CORS múltiple o rate limiting descentralizado.
* **Solución**: **Traefik Ingress Controller** como único punto de entrada:
  * Rutas: `/auth/*`, `/users/*`, `/transactions/*`, `/notifications/*`, `/worker/*`.
  * Middleware `StripPrefix`: Limpia los prefijos de enrutamiento antes de pasarlos a cada microservicio.
  * Middleware `RateLimit`: Protege los endpoints de autenticación y transferencias contra ataques de denegación de servicio (DoS).
* **Archivos representativos**:
  * `k8s/traefik-ingress.yaml`
  * `docs/api-gateway.md`

---

## 4. Resiliencia y Tolerancia a Fallos

### 4.1 Dead Letter Queue (DLQ) & Poison Pill Handling

* **Problema que resuelve**: Si un mensaje en Kafka está corrupto o malformado ("poison pill"), un consumidor ordinario crasheará en bucle infinito impidiendo procesar los mensajes siguientes.
* **Solución**: En `worker-service`, ante fallos de parseo o errores irrecuperables, el consumidor desvía el mensaje al tópico `transfer-events-dlq` con metadatos del error y persiste una alerta `DLQ_TRANSFER_FAILED` en la tabla de auditoría:

```typescript
// Fragmento de kafka-consumer.service.ts en worker-service:
try {
  const eventData = JSON.parse(rawMessage);
  await this.workerService.recordTransactionAudit(...);
} catch (error) {
  this.logger.error(`Error procesando mensaje Kafka: ${error.message}`);
  // Desvío automático al Dead Letter Queue
  await this.sendToDeadLetterQueue(topic, rawMessage, error.message);
}
```

* **Archivos representativos**:
  * `backend-nestjs/worker-service/src/adapters/inbound/kafka/kafka-consumer.service.ts` (líneas 56-85)

---

### 4.2 Idempotent Consumer & Deduplication Window

* **Problema que resuelve**: Kafka garantiza entrega *at-least-once*, por lo que rebalanceos de red pueden reenviar un mismo evento varias veces. Si `notification-service` procesa dos veces el mismo evento, el usuario recibiría correos duplicados.
* **Solución**: En `notification-service`, se implementa una ventana deslizante en memoria (`processedEventIds = new Set<string>()`, acotada a 2,000 elementos) que detecta y descarta silenciosamente mensajes ya procesados por `eventId`.
* **Archivos representativos**:
  * `backend-nestjs/notification-service/src/adapters/inbound/kafka/kafka-consumer.service.ts` (líneas 13, 49-68)

---

### 4.3 Retry with Exponential Backoff

* **Problema que resuelve**: Caídas transitorias de la red o del servidor SMTP (Maildev) no deben provocar la pérdida inmediata de una notificación.
* **Solución**: Reintentos automáticos con pausas progresivas ($2^{\text{intento}} \times 500\text{ms}$) hasta un máximo de 3 intentos antes de fallar:

```typescript
// Fragmento de kafka-consumer.service.ts en notification-service:
private async processWithRetry(payload: any, maxRetries = 3): Promise<void> {
  let attempt = 0;
  while (attempt < maxRetries) {
    try {
      await this.notificationService.createNotification(...);
      return;
    } catch (err: any) {
      attempt++;
      if (attempt >= maxRetries) throw err;
      const backoffMs = Math.pow(2, attempt) * 500;
      await new Promise((resolve) => setTimeout(resolve, backoffMs));
    }
  }
}
```

* **Archivos representativos**:
  * `backend-nestjs/notification-service/src/adapters/inbound/kafka/kafka-consumer.service.ts` (líneas 75-98)

---

### 4.4 Token Blacklist & Distributed Cache-Aside

* **Problema que resuelve**: Los JWT estándar son sin estado (stateless) y no pueden invalidarse antes de su expiración al cerrar sesión.
* **Solución**: `auth-service` almacena los tokens revocados en Redis con clave `blacklist:<jti>` y un TTL idéntico al tiempo de vida remanente del JWT. Los guardias de autenticación consultan Redis (patrón Cache-Aside) para validar que el token siga activo.
* **Archivos representativos**:
  * `backend-nestjs/auth-service/src/adapters/outbound/redis/token-blacklist.service.ts`

---

## 5. Observabilidad Distribuida

### 5.1 Distributed Tracing & Context Propagation (W3C / OTel)

* **Problema que resuelve**: En un flujo transaccional que pasa por Traefik -> Transaction Service -> tRPC -> User Service -> Kafka -> Worker Service, depurar errores sin correlación de trazas es casi imposible.
* **Solución**: OpenTelemetry Node SDK auto-instrumenta el runtime. El contexto de traza (`traceparent`, `tracestate`) se propaga en los encabezados HTTP/tRPC y en los headers de los mensajes de Kafka, unificando el ciclo de vida completo en **SigNoz APM**.
* **Archivos representativos**:
  * `backend-nestjs/user-service/src/infrastructure/telemetry.ts`
  * `backend-nestjs/transaction-service/src/adapters/outbound/trpc/user-service.trpc-adapter.ts`

---

### 5.2 Correlated Structured Logging (Winston + TraceID)

* **Problema que resuelve**: Logs desestructurados o sin identificar a qué petición pertenecen.
* **Solución**: Cada registro emitido por `winston` inyecta automáticamente el `traceId` y `spanId` extraídos del contexto activo de OpenTelemetry, permitiendo saltar directamente de un log con error en SigNoz a la traza completa de la petición.
* **Archivos representativos**:
  * `backend-nestjs/user-service/src/infrastructure/telemetry.ts` (función `createWinstonLogger`)

---

## 6. Matriz de Trazabilidad: Patrón vs Archivos de Código

| Patrón de Diseño | Categoría | Microservicio(s) Principal(es) | Archivos Clave en el Repositorio |
| :--- | :--- | :--- | :--- |
| **Hexagonal Architecture** | Estructural / Descomposición | Todos (5 servicios) | `domain/ports/`, `adapters/inbound/`, `adapters/outbound/` |
| **Database-per-Service** | Datos | Todos (5 servicios) | `prisma/schema.prisma` en cada servicio; `k8s/pgbouncer-core.yaml` |
| **Transactional Outbox** | Datos / Mensajería | `transaction-service`, `auth-service` | `infrastructure/outbox/outbox.service.ts`, `outbox-publisher.service.ts` |
| **CQRS** | Datos / Aplicación | `transaction-service` | `application/commands/`, `application/queries/` |
| **Saga (Compensating Tx)** | Transacciones | `transaction-service` | `application/commands/transfer-money.handler.ts` |
| **Idempotency Key / Lock** | Concurrencia / Resiliencia | `transaction-service` | `adapters/outbound/redis/idempotency.service.ts` |
| **Event-Driven (Pub/Sub)** | Mensajería | `transaction-service`, `notification-service`, `worker-service` | `adapters/outbound/kafka/`, `adapters/inbound/kafka/` |
| **Event Envelope** | Mensajería | Todos | `domain/entities/transfer-event.dto.ts` |
| **Type-Safe RPC (tRPC)** | Comunicación S2S | `user-service`, `transaction-service`, `auth-service`, `notification-service` | `adapters/inbound/trpc/user-trpc.router.ts`, `adapters/outbound/trpc/` |
| **API Gateway** | Enrutamiento / Seguridad | Infraestructura | `k8s/traefik-ingress.yaml`, `docs/api-gateway.md` |
| **Dead Letter Queue (DLQ)** | Resiliencia | `worker-service` | `adapters/inbound/kafka/kafka-consumer.service.ts` |
| **Idempotent Consumer** | Resiliencia | `notification-service` | `adapters/inbound/kafka/kafka-consumer.service.ts` |
| **Exponential Backoff** | Resiliencia | `notification-service` | `adapters/inbound/kafka/kafka-consumer.service.ts` |
| **Distributed Cache-Aside**| Rendimiento / Seguridad | `auth-service`, `user-service` | `adapters/outbound/redis/token-blacklist.service.ts` |
| **Distributed Tracing** | Observabilidad | Todos (5 servicios) | `src/infrastructure/telemetry.ts` |
