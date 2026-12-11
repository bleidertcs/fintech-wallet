# Guía de Comunicación Síncrona entre Microservicios con tRPC 🚀

Este documento describe la arquitectura, implementación y mejores prácticas del uso de **tRPC** en el ecosistema **FinTech Wallet** para la comunicación síncrona entre microservicios (Server-to-Server / S2S).

---

## 📑 Contenido

1. [¿Por qué tRPC en Microservicios?](#1-por-qué-trpc-en-microservicios)
2. [Topología y Arquitectura en FinTech Wallet](#2-topología-y-arquitectura-en-fintech-wallet)
3. [Implementación del Servidor tRPC (Inbound Adapter)](#3-implementación-del-servidor-trpc-inbound-adapter)
4. [Montaje del Router tRPC en NestJS (Express Adapter)](#4-montaje-del-router-trpc-en-nestjs-express-adapter)
5. [Implementación de Clientes tRPC (Outbound Adapter)](#5-implementación-de-clientes-trpc-outbound-adapter)
6. [Estrategias de Tipado Estricto (End-to-End Type Safety)](#6-estrategias-de-tipado-estricto-end-to-end-type-safety)
7. [Manejo de Errores y Códigos de Estado](#7-manejo-de-errores-y-códigos-de-estado)
8. [Propagación de Observabilidad (OpenTelemetry / SigNoz)](#8-propagación-de-observabilidad-opentelemetry--signoz)
9. [Guía Paso a Paso: Agregar un Nuevo Procedimiento tRPC](#9-guía-paso-a-paso-agregar-un-nuevo-procedimiento-trpc)
10. [Testing y Mocking en NestJS](#10-testing-y-mocking-en-nestjs)
11. [Troubleshooting y Comandos de Verificación](#11-troubleshooting-y-comandos-de-verificación)

---

## 1. ¿Por qué tRPC en Microservicios?

En arquitecturas distribuidas construidas 100% con **Node.js y TypeScript**, tRPC ofrece una alternativa superior a REST tradicional y más liviana que gRPC:

| Criterio | REST Clásico | gRPC | tRPC |
| :--- | :--- | :--- | :--- |
| **Definición de Contrato** | OpenAPI / Swagger manual o decoradores | Archivos `.proto` | Código TypeScript puro + esquemas Zod |
| **Type Safety** | Requiere generadores externos de código | Requiere compilación `protoc` | **100% Nativo en tiempo de compilación** |
| **Validación de Datos** | `class-validator` / `ValidationPipe` | Tipos estáticos Protobuf | **Zod** en runtime |
| **Serialización / Red** | JSON / HTTP 1.1 | Binario HTTP/2 | JSON / HTTP 1.1 (con batching automático) |
| **Curva de Adopción** | Baja | Media/Alta (toolchain C++/Go) | **Muy Baja en ecosistemas TypeScript** |

### Principales Ventajas en FinTech Wallet:
* **Batching automático**: Mediante `httpBatchLink`, tRPC agrupa múltiples llamadas concurrentes en una sola petición HTTP, reduciendo la sobrecarga de sockets de red.
* **Refactorización Segura**: Cambiar el nombre de un campo o parámetro en `user-service` produce errores en tiempo de compilación en `transaction-service`, eliminando discrepancias silenciosas en producción.
* **Integración con Arquitectura Hexagonal**: tRPC encaja de forma limpia como un **Adaptador de Entrada (Inbound Adapter)** en el servidor y como un **Adaptador de Salida (Outbound Adapter)** en los clientes.

---

## 2. Topología y Arquitectura en FinTech Wallet

En nuestro ecosistema, `user-service` actúa como el **Servidor tRPC**, mientras que `transaction-service`, `auth-service` y `notification-service` actúan como **Clientes tRPC**:

```mermaid
graph TD
    subgraph S2SClients ["Clientes tRPC (Outbound Adapters)"]
        TxSvc["transaction-service<br>(Puerto: 3003)"]
        AuthSvc["auth-service<br>(Puerto: 3001)"]
        NotifSvc["notification-service<br>(Puerto: 3004)"]
    end

    subgraph NetworkRouting ["Red Interna (K8s / Podman Compose)"]
        K8sSvc["user-service.fintech.svc.cluster.local:8082<br>(Interno K8s: 3002)"]
    end

    subgraph tRPCServer ["Servidor tRPC (Inbound Adapter)"]
        UserRouter["UserTrpcRouter (/trpc)<br>• getUserById<br>• getUserByEmail<br>• updateBalance"]
        DomainService["IUserServicePort<br>(UserUseCases)"]
    end

    TxSvc -->|"createTRPCProxyClient<br>query(getUserById)<br>mutate(updateBalance)"| K8sSvc
    AuthSvc -->|"mutate(updateBalance)"| K8sSvc
    NotifSvc -->|"query(getUserById)"| K8sSvc
    K8sSvc --> UserRouter
    UserRouter --> DomainService
```

---

## 3. Implementación del Servidor tRPC (Inbound Adapter)

El router se encuentra en `backend-nestjs/user-service/src/adapters/inbound/trpc/user-trpc.router.ts`. 

Utiliza la inyección de dependencias de NestJS para delegar las operaciones al puerto de dominio `IUserServicePort`:

```typescript
import { initTRPC, TRPCError } from '@trpc/server';
import { z } from 'zod';
import { Injectable, Inject } from '@nestjs/common';
import { IUserServicePort, USER_SERVICE_PORT } from '../../../domain/ports/inbound/user.service.port';

// 1. Inicialización de tRPC
const t = initTRPC.create();

export const router = t.router;
export const publicProcedure = t.procedure;

@Injectable()
export class UserTrpcRouter {
  constructor(
    @Inject(USER_SERVICE_PORT)
    private readonly userService: IUserServicePort,
  ) {}

  // 2. Definición del Router con validación Zod
  createRouter() {
    return router({
      getUserById: publicProcedure
        .input(z.object({ id: z.number() }))
        .query(async ({ input }) => {
          try {
            const profile = await this.userService.getProfileById(input.id);
            return profile.toJSON();
          } catch (err: any) {
            throw new TRPCError({
              code: 'NOT_FOUND',
              message: err.message,
            });
          }
        }),

      getUserByEmail: publicProcedure
        .input(z.object({ email: z.string().email() }))
        .query(async ({ input }) => {
          try {
            const profile = await this.userService.getProfileByEmail(input.email);
            return profile.toJSON();
          } catch (err: any) {
            throw new TRPCError({
              code: 'NOT_FOUND',
              message: err.message,
            });
          }
        }),

      updateBalance: publicProcedure
        .input(z.object({ id: z.number(), amount: z.number() }))
        .mutation(async ({ input }) => {
          return this.userService.updateBalance(input.id, input.amount);
        }),
    });
  }
}

// 3. Exportación del tipo de la API para los clientes
export type AppRouter = ReturnType<UserTrpcRouter['createRouter']>;
```

### Elementos Clave:
* `query`: Operación idempotente de solo lectura (equivalente a `GET` en REST).
* `mutation`: Operación que produce efectos colaterales y modifica estado (equivalente a `POST`/`PUT`/`PATCH`).
* `input(z.object(...))`: Validación de esquema en tiempo de ejecución con **Zod**. Peticiones con tipos inválidos son rechazadas automáticamente antes de llegar a la lógica de negocio.
* `export type AppRouter`: Tipo TypeScript exportado que contiene la firma de todos los procedimientos, entradas y salidas.

---

## 4. Montaje del Router tRPC en NestJS (Express Adapter)

El router de tRPC se expone a través del middleware de Express en `user-service/src/main.ts`:

```typescript
import * as trpcExpress from '@trpc/server/adapters/express';
import { UserTrpcRouter } from './adapters/inbound/trpc/user-trpc.router';

async function bootstrap() {
  const app = await NestFactory.create(AppModule);

  // Obtener la instancia del Router inyectada por NestJS
  const trpcRouter = app.get(UserTrpcRouter);

  // Montar el middleware bajo la ruta /trpc
  app.use(
    '/trpc',
    trpcExpress.createExpressMiddleware({
      router: trpcRouter.createRouter(),
      // Opcional: inyección de contexto (req, res, headers)
      createContext: ({ req, res }) => ({ req, res }),
    }),
  );

  const httpPort = process.env.PORT || 3002;
  await app.listen(httpPort);
}
bootstrap();
```

Y en el módulo de NestJS (`user-service/src/app.module.ts`), se registra como proveedor:

```typescript
@Module({
  imports: [ConfigModule, PrismaModule],
  controllers: [UserController, HealthController],
  providers: [
    UserTrpcRouter,
    {
      provide: USER_SERVICE_PORT,
      useClass: UserUseCases,
    },
  ],
})
export class AppModule {}
```

---

## 5. Implementación de Clientes tRPC (Outbound Adapter)

Los microservicios que consumen el servicio de usuarios implementan el patrón **Puerto de Salida / Adaptador de Salida**.

### Ejemplo: `transaction-service`

En `transaction-service/src/adapters/outbound/trpc/user-service.trpc-adapter.ts`:

```typescript
import { Injectable, Logger } from '@nestjs/common';
import { ConfigService } from '@nestjs/config';
import { createTRPCProxyClient, httpBatchLink } from '@trpc/client';
import {
  UserServiceClientPort,
  UserResponseDto,
  UpdateBalanceResponseDto,
} from '../../../domain/ports/outbound/user-service-client.port';

@Injectable()
export class UserServiceTrpcAdapter implements UserServiceClientPort {
  private readonly logger = new Logger(UserServiceTrpcAdapter.name);
  private readonly client: any; // Ver sección de tipado estricto

  constructor(private readonly configService: ConfigService) {
    const userServiceUrl = this.configService.get<string>(
      'USER_SERVICE_URL',
      'http://user-service:3002',
    );
    const baseUrl = userServiceUrl.replace(/\/$/, '');

    // Inicialización del cliente tRPC con batching HTTP
    this.client = createTRPCProxyClient({
      links: [
        httpBatchLink({
          url: `${baseUrl}/trpc`,
        }),
      ],
    });
  }

  async getUser(userId: number): Promise<UserResponseDto> {
    try {
      // Invocación RPC tipada
      const response = await this.client.getUserById.query({ id: Number(userId) });
      return {
        id: Number(response.id),
        name: response.name,
        email: response.email,
        balance: Number(response.balance),
        dailyLimit: Number(response.dailyLimit || 10000),
      };
    } catch (error: any) {
      this.logger.error(`Error al consultar perfil por tRPC (userId=${userId}): ${error.message}`);
      throw error;
    }
  }

  async updateBalance(userId: number, amount: number): Promise<UpdateBalanceResponseDto> {
    try {
      const success = await this.client.updateBalance.mutate({ id: Number(userId), amount });
      return {
        success: Boolean(success),
        message: success ? 'Saldo actualizado exitosamente' : 'Error actualizando saldo',
      };
    } catch (error: any) {
      this.logger.error(`Error al actualizar saldo por tRPC (userId=${userId}): ${error.message}`);
      throw error;
    }
  }
}
```

---

## 6. Estrategias de Tipado Estricto (End-to-End Type Safety)

Para evitar el uso de `any` en los clientes y desbloquear el autocompletado y validación de tipos entre microservicios, se utilizan las siguientes estrategias:

### Estrategia A: Tipos compartidos por importación relativa de tipo (Recomendada en Monorepos)
Debido a que TypeScript sólo compila tipos en build-time, se puede importar el tipo `AppRouter` sin acoplar el código de runtime:

```typescript
import { createTRPCProxyClient, httpBatchLink } from '@trpc/client';
import type { AppRouter } from '../../../../user-service/src/adapters/inbound/trpc/user-trpc.router';

@Injectable()
export class UserServiceTrpcAdapter implements UserServiceClientPort {
  private readonly client = createTRPCProxyClient<AppRouter>({
    links: [
      httpBatchLink({
        url: `${process.env.USER_SERVICE_URL}/trpc`,
      }),
    ],
  });
  
  async getUser(userId: number) {
    // TypeScript autocompleta getUserById y valida el input { id: number }
    return await this.client.getUserById.query({ id: userId });
  }
}
```

> [!NOTE]
> El uso de `import type { AppRouter }` garantiza que **ningún código JavaScript de `user-service` sea empaquetado** en el bundle del cliente; solo se consumen los metadatos de tipos durante el chequeo estático.

### Estrategia B: Paquete de Contratos `@fintech/contracts`
Para entornos con repositorios desacoplados o pipelines de CI/CD independientes:
1. Publicar un paquete interno o librería TypeScript compartida que solo contenga los routers tRPC e interfaces DTO.
2. Cada servicio consumidor instala `@fintech/contracts` como `devDependencies`.

---

## 7. Manejo de Errores y Códigos de Estado

tRPC traduce automáticamente los errores a códigos de estado HTTP estándar:

| Código `TRPCError` | Código HTTP | Caso de Uso |
| :--- | :---: | :--- |
| `NOT_FOUND` | 404 | Perfil o recurso no encontrado |
| `BAD_REQUEST` | 400 | Entrada inválida según esquema Zod |
| `UNAUTHORIZED` | 401 | Token JWT ausente o vencido |
| `FORBIDDEN` | 403 | Permisos insuficientes |
| `CONFLICT` | 409 | Conflicto de unicidad (ej: email duplicado) |
| `TIMEOUT` | 408 | Tiempo de espera agotado al conectar con downstream |
| `INTERNAL_SERVER_ERROR`| 500 | Excepción de base de datos no controlada |

### Estructura de Respuesta de Error de tRPC:

```json
{
  "error": {
    "message": "Usuario con ID 999 no existe",
    "code": -32004,
    "data": {
      "code": "NOT_FOUND",
      "httpStatus": 404,
      "stack": "..."
    }
  }
}
```

En el cliente, las excepciones de tRPC son capturadas mediante bloques `try / catch`:

```typescript
import { TRPCClientError } from '@trpc/client';

try {
  await this.client.getUserById.query({ id: 999 });
} catch (error) {
  if (error instanceof TRPCClientError) {
    if (error.data?.code === 'NOT_FOUND') {
      this.logger.warn('Usuario no encontrado');
    }
  }
}
```

---

## 8. Propagación de Observabilidad (OpenTelemetry / SigNoz)

Para que las llamadas tRPC mantengan la continuidad de la traza distribuida a través de los microservicios en **SigNoz**, se propaga el encabezado `traceparent` estándar del W3C:

```typescript
import { createTRPCProxyClient, httpBatchLink } from '@trpc/client';
import { propagation, context } from '@opentelemetry/api';

this.client = createTRPCProxyClient<AppRouter>({
  links: [
    httpBatchLink({
      url: `${baseUrl}/trpc`,
      headers() {
        const outputHeaders: Record<string, string> = {};
        // Inyecta el contexto de traza activo (traceparent, tracestate)
        propagation.inject(context.active(), outputHeaders);
        return outputHeaders;
      },
    }),
  ],
});
```

Al llegar al `user-service`, el SDK de OpenTelemetry (`startTelemetry()`) extrae automáticamente el encabezado `traceparent` del request HTTP entrante, vinculando la operación hija a la traza originada en `transaction-service`.

---

## 9. Guía Paso a Paso: Agregar un Nuevo Procedimiento tRPC

### Paso 1: Actualizar el Router en el Servidor (`user-service`)
Abre [user-trpc.router.ts](file:///c:/dev/DevOps/fintech-wallet/backend-nestjs/user-service/src/adapters/inbound/trpc/user-trpc.router.ts) y añade el procedimiento:

```typescript
checkKycStatus: publicProcedure
  .input(z.object({ userId: z.number() }))
  .query(async ({ input }) => {
    const status = await this.userService.getKycStatus(input.userId);
    return { isVerified: status === 'APPROVED' };
  }),
```

### Paso 2: Ejecutar la llamada desde el Adaptador del Cliente
En el cliente correspondiente (ej. `transaction-service`):

```typescript
async checkUserKyc(userId: number): Promise<boolean> {
  const result = await this.client.checkKycStatus.query({ userId });
  return result.isVerified;
}
```

---

## 10. Testing y Mocking en NestJS

### Mocking del Cliente tRPC en Tests Unitarios
Para testear servicios que consumen tRPC sin levantar el servidor remoto:

```typescript
describe('UserServiceTrpcAdapter', () => {
  let adapter: UserServiceTrpcAdapter;
  let mockClient: any;

  beforeEach(async () => {
    mockClient = {
      getUserById: {
        query: jest.fn().mockResolvedValue({
          id: 1,
          name: 'Juan Pérez',
          email: 'juan@test.com',
          balance: 5000,
        }),
      },
      updateBalance: {
        mutate: jest.fn().mockResolvedValue(true),
      },
    };

    const module = await Test.createTestingModule({
      providers: [
        UserServiceTrpcAdapter,
        {
          provide: ConfigService,
          useValue: { get: () => 'http://localhost:3002' },
        },
      ],
    }).compile();

    adapter = module.get<UserServiceTrpcAdapter>(UserServiceTrpcAdapter);
    // Inyectar el mock directamente
    (adapter as any).client = mockClient;
  });

  it('debe retornar los datos del usuario mapeados', async () => {
    const user = await adapter.getUser(1);
    expect(user.email).toBe('juan@test.com');
    expect(mockClient.getUserById.query).toHaveBeenCalledWith({ id: 1 });
  });
});
```

---

## 11. Troubleshooting y Comandos de Verificación

### Probar un Procedimiento con `curl`
Dado que tRPC funciona sobre HTTP estándar, puedes ejecutar consultas manuales directamente:

#### 1. Query `getUserById` (HTTP GET con batching):
```bash
# Formato: /trpc/<procedimiento>?batch=1&input={"0":{"json":{"id":1}}}
curl -s "http://localhost:3002/trpc/getUserById?batch=1&input=%7B%220%22%3A%7B%22json%22%3A%7B%22id%22%3A1%7D%7D%7D" | jq .
```

#### 2. Mutation `updateBalance` (HTTP POST):
```bash
curl -X POST http://localhost:3002/trpc/updateBalance \
  -H "Content-Type: application/json" \
  -d '{"id": 1, "amount": 250.00}' | jq .
```

### Verificación en Kubernetes
Para verificar la conectividad interna entre pods:

```bash
# Ejecutar curl desde el pod de transaction-service hacia user-service
kubectl exec -it -n fintech deployment/transaction-service -- \
  curl -s "http://user-service:8082/trpc/getUserById?batch=1&input=%7B%220%22%3A%7B%22json%22%3A%7B%22id%22%3A1%7D%7D%7D"
```
