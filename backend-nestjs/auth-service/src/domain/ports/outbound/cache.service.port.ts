export const CACHE_SERVICE_PORT = Symbol('CACHE_SERVICE_PORT');

export interface RefreshTokenRecord {
  userId: string;
  email: string;
  role: string;
  familyId: string;
  sessionId: string;
  used: boolean;
}

export interface ActiveSessionRecord {
  sessionId: string;
  familyId: string;
  userAgent: string;
  ip: string;
  createdAt: string;
  lastActiveAt: string;
}

export interface CacheServicePort {
  addToBlacklist(token: string, ttlSeconds: number): Promise<void>;
  isBlacklisted(token: string): Promise<boolean>;

  incrementLoginAttempts(email: string, windowSeconds: number): Promise<number>;
  resetLoginAttempts(email: string): Promise<void>;
  lockAccount(email: string, ttlSeconds: number): Promise<void>;
  getAccountLockTtl(email: string): Promise<number>;

  storeRefreshToken(
    jti: string,
    record: RefreshTokenRecord,
    ttlSeconds: number,
  ): Promise<void>;
  getRefreshToken(jti: string): Promise<RefreshTokenRecord | null>;
  markRefreshTokenUsed(jti: string, ttlSeconds: number): Promise<void>;
  revokeRefreshFamily(familyId: string, ttlSeconds: number): Promise<void>;
  isRefreshFamilyRevoked(familyId: string): Promise<boolean>;

  saveSession(
    userId: string,
    session: ActiveSessionRecord,
    ttlSeconds: number,
  ): Promise<void>;
  getUserSessions(userId: string): Promise<ActiveSessionRecord[]>;
  revokeSession(userId: string, sessionId: string): Promise<string | null>;
}
