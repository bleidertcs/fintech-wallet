import {
  Injectable,
  Logger,
  OnModuleInit,
  OnModuleDestroy,
  BadRequestException,
  NotFoundException,
} from '@nestjs/common';
import { ConfigService } from '@nestjs/config';
import { randomUUID } from 'crypto';
import Redis from 'ioredis';

export interface QrIntentPayload {
  intentId: string;
  recipientId: number;
  amount?: number;
  currency: string;
  description?: string;
  singleUse: boolean;
  createdAt: string;
  expiresAt: string;
}

export interface CreateQrIntentParams {
  recipientId: number;
  amount?: number;
  currency?: string;
  description?: string;
  ttlSeconds?: number;
}

@Injectable()
export class QrIntentService implements OnModuleInit, OnModuleDestroy {
  private readonly logger = new Logger(QrIntentService.name);
  private redisClient?: Redis;
  private readonly QR_PREFIX = 'transaction:qr-intent:';
  private readonly fallbackStore = new Map<
    string,
    { payload: QrIntentPayload; expiresAtMs: number }
  >();

  constructor(private readonly configService: ConfigService) {}

  onModuleInit() {
    const host = this.configService.get<string>('REDIS_HOST', 'localhost');
    const port = this.configService.get<number>('REDIS_PORT', 6379);

    this.redisClient = new Redis({
      host,
      port,
      retryStrategy: (times) => Math.min(times * 100, 3000),
    });

    this.redisClient.on('error', (err) => {
      this.logger.warn(`Redis QR intent fallback activo: ${err.message}`);
    });
  }

  onModuleDestroy() {
    this.redisClient?.disconnect();
  }

  async createIntent(params: CreateQrIntentParams): Promise<QrIntentPayload> {
    const ttlSeconds = Math.min(Math.max(params.ttlSeconds ?? 300, 30), 1800);
    const now = new Date();
    const expiresAt = new Date(now.getTime() + ttlSeconds * 1000);
    const intentId = randomUUID();

    const payload: QrIntentPayload = {
      intentId,
      recipientId: params.recipientId,
      ...(params.amount !== undefined ? { amount: params.amount } : {}),
      currency: params.currency ?? 'VES',
      ...(params.description ? { description: params.description } : {}),
      singleUse: true,
      createdAt: now.toISOString(),
      expiresAt: expiresAt.toISOString(),
    };

    try {
      if (this.redisClient) {
        await this.redisClient.set(
          this.QR_PREFIX + intentId,
          JSON.stringify(payload),
          'EX',
          ttlSeconds,
        );
        return payload;
      }
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : 'Unknown error';
      this.logger.warn(`Usando store en memoria para QR intent: ${msg}`);
    }

    this.fallbackStore.set(intentId, {
      payload,
      expiresAtMs: expiresAt.getTime(),
    });
    return payload;
  }

  async getIntent(intentId: string): Promise<QrIntentPayload> {
    try {
      if (this.redisClient) {
        const raw = await this.redisClient.get(this.QR_PREFIX + intentId);
        if (raw) {
          return JSON.parse(raw) as QrIntentPayload;
        }
      }
    } catch {
      // Fallback to in-memory store
    }

    const mem = this.fallbackStore.get(intentId);
    if (mem && mem.expiresAtMs > Date.now()) {
      return mem.payload;
    }
    if (mem) {
      this.fallbackStore.delete(intentId);
    }

    throw new NotFoundException(
      'Código QR dinámico no encontrado, expirado o ya utilizado',
    );
  }

  async consumeIntent(intentId: string): Promise<QrIntentPayload> {
    try {
      if (this.redisClient) {
        const raw = await this.redisClient.getdel(this.QR_PREFIX + intentId);
        if (raw) {
          return JSON.parse(raw) as QrIntentPayload;
        }
      }
    } catch {
      // Fallback to atomic-like in-memory delete
    }

    const mem = this.fallbackStore.get(intentId);
    if (mem) {
      this.fallbackStore.delete(intentId);
      if (mem.expiresAtMs > Date.now()) {
        return mem.payload;
      }
    }

    throw new BadRequestException(
      'El código QR dinámico ya fue utilizado o ha expirado',
    );
  }
}
