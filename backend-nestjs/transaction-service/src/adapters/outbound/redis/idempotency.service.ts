import {
  Injectable,
  Logger,
  OnModuleInit,
  OnModuleDestroy,
} from '@nestjs/common';
import { ConfigService } from '@nestjs/config';
import { Prisma } from '@prisma/client';
import { createHash } from 'crypto';
import { PrismaService } from '../../../adapters/outbound/persistence/prisma.service';
import Redis from 'ioredis';

@Injectable()
export class IdempotencyService implements OnModuleInit, OnModuleDestroy {
  private readonly logger = new Logger(IdempotencyService.name);
  private redisClient: Redis;
  private readonly IDEMPOTENCY_PREFIX = 'transaction:idempotency:';

  constructor(
    private readonly configService: ConfigService,
    private readonly prisma: PrismaService,
  ) {}

  onModuleInit() {
    const host = this.configService.get<string>('REDIS_HOST', 'localhost');
    const port = this.configService.get<number>('REDIS_PORT', 6379);

    this.redisClient = new Redis({
      host,
      port,
      retryStrategy: (times) => Math.min(times * 100, 3000),
    });

    this.redisClient.on('connect', () => {
      this.logger.log(`Conectado exitosamente a Redis en ${host}:${port}`);
    });

    this.redisClient.on('error', (err) => {
      this.logger.error(`Error en la conexión a Redis: ${err.message}`);
    });
  }

  onModuleDestroy() {
    this.redisClient?.disconnect();
  }

  computeRequestHash(payload: Record<string, unknown>): string {
    return createHash('sha256').update(JSON.stringify(payload)).digest('hex');
  }

  async acquireLock(
    idempotencyKey?: string,
    userId?: bigint,
    lockTtlSeconds: number = 60,
  ): Promise<boolean> {
    if (!idempotencyKey || idempotencyKey.trim() === '') {
      return true;
    }

    // 1. Check persistent DB record first
    if (userId) {
      try {
        const record = await this.prisma.idempotencyRecord.findUnique({
          where: {
            user_key_unique: {
              userId,
              key: idempotencyKey,
            },
          },
        });
        if (record) {
          return false;
        }
      } catch {
        // Fallback to Redis
      }
    }

    // 2. Atomic SET NX in Redis
    try {
      const result = await this.redisClient.set(
        this.IDEMPOTENCY_PREFIX + idempotencyKey,
        'PROCESSING',
        'EX',
        lockTtlSeconds,
        'NX',
      );

      return result === 'OK';
    } catch (err: unknown) {
      const message = err instanceof Error ? err.message : 'Unknown error';
      this.logger.warn(`Redis lock fallback: ${message}`);
      return true;
    }
  }

  async isDuplicateKey(
    idempotencyKey?: string,
    userId?: bigint,
  ): Promise<boolean> {
    if (!idempotencyKey || idempotencyKey.trim() === '') {
      return false;
    }
    // 1. Fast check Redis
    try {
      const existsInRedis = await this.redisClient.exists(
        this.IDEMPOTENCY_PREFIX + idempotencyKey,
      );
      if (existsInRedis === 1) {
        return true;
      }
    } catch (err: unknown) {
      const message = err instanceof Error ? err.message : 'Unknown error';
      this.logger.warn(`Redis fallback para idempotencia: ${message}`);
    }

    // 2. Durable check PostgreSQL if userId is provided
    if (userId) {
      const record = await this.prisma.idempotencyRecord.findUnique({
        where: {
          user_key_unique: {
            userId,
            key: idempotencyKey,
          },
        },
      });
      if (record) {
        return true;
      }
    }

    return false;
  }

  async registerKey(
    idempotencyKey?: string,
    userId?: bigint,
    ttlHours: number = 24,
    requestHash?: string,
    response?: Prisma.InputJsonValue,
  ): Promise<void> {
    if (!idempotencyKey || idempotencyKey.trim() === '') {
      return;
    }

    // 1. Register in Redis
    try {
      const ttlSeconds = ttlHours * 3600;
      await this.redisClient.set(
        this.IDEMPOTENCY_PREFIX + idempotencyKey,
        'PROCESSED',
        'EX',
        ttlSeconds,
      );
    } catch (err: unknown) {
      const message = err instanceof Error ? err.message : 'Unknown error';
      this.logger.error(`Error registrando idempotencia en Redis: ${message}`);
    }

    // 2. Persist durable record in PostgreSQL
    if (userId) {
      try {
        await this.prisma.idempotencyRecord.upsert({
          where: {
            user_key_unique: {
              userId,
              key: idempotencyKey,
            },
          },
          create: {
            userId,
            key: idempotencyKey,
            ...(requestHash ? { requestHash } : {}),
            ...(response !== undefined ? { response } : {}),
            status: 'COMPLETED',
          },
          update: {
            ...(requestHash ? { requestHash } : {}),
            ...(response !== undefined ? { response } : {}),
            status: 'COMPLETED',
          },
        });
      } catch (err: unknown) {
        const message = err instanceof Error ? err.message : 'Unknown error';
        this.logger.error(
          `Error guardando idempotencia durable en PostgreSQL: ${message}`,
        );
      }
    }
  }

  async removeKey(idempotencyKey?: string, userId?: bigint): Promise<void> {
    if (idempotencyKey && idempotencyKey.trim() !== '') {
      try {
        await this.redisClient.del(this.IDEMPOTENCY_PREFIX + idempotencyKey);
      } catch {
        // ignore
      }
      if (userId) {
        try {
          await this.prisma.idempotencyRecord.deleteMany({
            where: {
              userId,
              key: idempotencyKey,
            },
          });
        } catch {
          // ignore
        }
      }
    }
  }
}
