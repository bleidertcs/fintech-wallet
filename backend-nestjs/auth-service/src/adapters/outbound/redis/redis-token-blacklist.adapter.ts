import { Injectable, Inject, OnModuleDestroy, Logger } from '@nestjs/common';
import { ConfigType } from '@nestjs/config';
import Redis from 'ioredis';
import { appConfig } from '../../../infrastructure/config/app.config';
import {
  CacheServicePort,
  RefreshTokenRecord,
  ActiveSessionRecord,
} from '../../../domain/ports/outbound/cache.service.port';

@Injectable()
export class RedisTokenBlacklistAdapter
  implements CacheServicePort, OnModuleDestroy
{
  private readonly logger = new Logger(RedisTokenBlacklistAdapter.name);
  private readonly redisClient: Redis;
  private static readonly BLACKLIST_PREFIX = 'token:blacklist:';
  private static readonly ATTEMPTS_PREFIX = 'auth:attempts:';
  private static readonly LOCKOUT_PREFIX = 'auth:lockout:';
  private static readonly REFRESH_PREFIX = 'auth:refresh:';
  private static readonly FAMILY_REVOKED_PREFIX = 'auth:family:revoked:';
  private static readonly SESSIONS_PREFIX = 'auth:sessions:';

  constructor(
    @Inject(appConfig.KEY)
    private readonly config: ConfigType<typeof appConfig>,
  ) {
    this.redisClient = new Redis({
      host: this.config.redis.host,
      port: this.config.redis.port,
      lazyConnect: true,
    });
  }

  private errorMessage(err: unknown): string {
    return err instanceof Error ? err.message : 'Unknown Redis error';
  }

  async addToBlacklist(token: string, ttlSeconds: number): Promise<void> {
    const key = `${RedisTokenBlacklistAdapter.BLACKLIST_PREFIX}${token}`;
    if (ttlSeconds > 0) {
      await this.redisClient.set(key, 'revoked', 'EX', ttlSeconds);
    }
  }

  async isBlacklisted(token: string): Promise<boolean> {
    const key = `${RedisTokenBlacklistAdapter.BLACKLIST_PREFIX}${token}`;
    try {
      const exists = await this.redisClient.exists(key);
      return exists === 1;
    } catch (err: unknown) {
      this.logger.warn(
        `Redis isBlacklisted fallback: ${this.errorMessage(err)}`,
      );
      return false;
    }
  }

  async incrementLoginAttempts(
    email: string,
    windowSeconds: number,
  ): Promise<number> {
    const key = `${RedisTokenBlacklistAdapter.ATTEMPTS_PREFIX}${email}`;
    try {
      const count = await this.redisClient.incr(key);
      if (count === 1 && windowSeconds > 0) {
        await this.redisClient.expire(key, windowSeconds);
      }
      return count;
    } catch (err: unknown) {
      this.logger.warn(
        `Redis incrementLoginAttempts fallback: ${this.errorMessage(err)}`,
      );
      return 0;
    }
  }

  async resetLoginAttempts(email: string): Promise<void> {
    const key = `${RedisTokenBlacklistAdapter.ATTEMPTS_PREFIX}${email}`;
    try {
      await this.redisClient.del(key);
    } catch (err: unknown) {
      this.logger.warn(
        `Redis resetLoginAttempts fallback: ${this.errorMessage(err)}`,
      );
    }
  }

  async lockAccount(email: string, ttlSeconds: number): Promise<void> {
    const key = `${RedisTokenBlacklistAdapter.LOCKOUT_PREFIX}${email}`;
    try {
      if (ttlSeconds > 0) {
        await this.redisClient.set(key, 'locked', 'EX', ttlSeconds);
      }
    } catch (err: unknown) {
      this.logger.warn(`Redis lockAccount fallback: ${this.errorMessage(err)}`);
    }
  }

  async getAccountLockTtl(email: string): Promise<number> {
    const key = `${RedisTokenBlacklistAdapter.LOCKOUT_PREFIX}${email}`;
    try {
      const ttl = await this.redisClient.ttl(key);
      return ttl > 0 ? ttl : 0;
    } catch (err: unknown) {
      this.logger.warn(
        `Redis getAccountLockTtl fallback: ${this.errorMessage(err)}`,
      );
      return 0;
    }
  }

  async storeRefreshToken(
    jti: string,
    record: RefreshTokenRecord,
    ttlSeconds: number,
  ): Promise<void> {
    const key = `${RedisTokenBlacklistAdapter.REFRESH_PREFIX}${jti}`;
    try {
      if (ttlSeconds > 0) {
        await this.redisClient.set(
          key,
          JSON.stringify(record),
          'EX',
          ttlSeconds,
        );
      }
    } catch (err: unknown) {
      this.logger.warn(
        `Redis storeRefreshToken fallback: ${this.errorMessage(err)}`,
      );
    }
  }

  async getRefreshToken(jti: string): Promise<RefreshTokenRecord | null> {
    const key = `${RedisTokenBlacklistAdapter.REFRESH_PREFIX}${jti}`;
    try {
      const raw = await this.redisClient.get(key);
      if (!raw) return null;
      return JSON.parse(raw) as RefreshTokenRecord;
    } catch (err: unknown) {
      this.logger.warn(
        `Redis getRefreshToken fallback: ${this.errorMessage(err)}`,
      );
      return null;
    }
  }

  async markRefreshTokenUsed(jti: string, ttlSeconds: number): Promise<void> {
    const existing = await this.getRefreshToken(jti);
    if (!existing) return;
    await this.storeRefreshToken(jti, { ...existing, used: true }, ttlSeconds);
  }

  async revokeRefreshFamily(
    familyId: string,
    ttlSeconds: number,
  ): Promise<void> {
    const key = `${RedisTokenBlacklistAdapter.FAMILY_REVOKED_PREFIX}${familyId}`;
    try {
      if (ttlSeconds > 0) {
        await this.redisClient.set(key, 'revoked', 'EX', ttlSeconds);
      }
    } catch (err: unknown) {
      this.logger.warn(
        `Redis revokeRefreshFamily fallback: ${this.errorMessage(err)}`,
      );
    }
  }

  async isRefreshFamilyRevoked(familyId: string): Promise<boolean> {
    const key = `${RedisTokenBlacklistAdapter.FAMILY_REVOKED_PREFIX}${familyId}`;
    try {
      const exists = await this.redisClient.exists(key);
      return exists === 1;
    } catch (err: unknown) {
      this.logger.warn(
        `Redis isRefreshFamilyRevoked fallback: ${this.errorMessage(err)}`,
      );
      return false;
    }
  }

  async saveSession(
    userId: string,
    session: ActiveSessionRecord,
    ttlSeconds: number,
  ): Promise<void> {
    const key = `${RedisTokenBlacklistAdapter.SESSIONS_PREFIX}${userId}`;
    try {
      await this.redisClient.hset(
        key,
        session.sessionId,
        JSON.stringify(session),
      );
      if (ttlSeconds > 0) {
        await this.redisClient.expire(key, ttlSeconds);
      }
    } catch (err: unknown) {
      this.logger.warn(`Redis saveSession fallback: ${this.errorMessage(err)}`);
    }
  }

  async getUserSessions(userId: string): Promise<ActiveSessionRecord[]> {
    const key = `${RedisTokenBlacklistAdapter.SESSIONS_PREFIX}${userId}`;
    try {
      const rawMap = await this.redisClient.hgetall(key);
      const sessions: ActiveSessionRecord[] = [];
      for (const raw of Object.values(rawMap)) {
        try {
          sessions.push(JSON.parse(raw) as ActiveSessionRecord);
        } catch {
          // skip malformed session entry
        }
      }
      return sessions;
    } catch (err: unknown) {
      this.logger.warn(
        `Redis getUserSessions fallback: ${this.errorMessage(err)}`,
      );
      return [];
    }
  }

  async revokeSession(
    userId: string,
    sessionId: string,
  ): Promise<string | null> {
    const key = `${RedisTokenBlacklistAdapter.SESSIONS_PREFIX}${userId}`;
    try {
      const raw = await this.redisClient.hget(key, sessionId);
      await this.redisClient.hdel(key, sessionId);
      if (!raw) return null;
      const parsed = JSON.parse(raw) as ActiveSessionRecord;
      return parsed.familyId || null;
    } catch (err: unknown) {
      this.logger.warn(
        `Redis revokeSession fallback: ${this.errorMessage(err)}`,
      );
      return null;
    }
  }

  async onModuleDestroy() {
    try {
      await this.redisClient.quit();
    } catch {
      // ignore if lazyConnect was never opened
    }
  }
}
