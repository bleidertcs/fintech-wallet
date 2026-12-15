import { User } from '../../entities/user.entity';
import { ActiveSessionRecord } from '../outbound/cache.service.port';

export const AUTH_SERVICE_PORT = Symbol('AUTH_SERVICE_PORT');

export interface SessionMetadata {
  ip?: string;
  userAgent?: string;
}

export interface AuthResult {
  token?: string | null;
  refreshToken?: string | null;
  sessionId?: string | null;
  user: User;
  requiresTotp?: boolean;
}

export interface TotpSetupResult {
  secret: string;
  qrCodeUrl: string;
}

export interface AuthServicePort {
  register(email: string, password: string, name?: string): Promise<User>;
  login(
    email: string,
    password: string,
    meta?: SessionMetadata,
  ): Promise<AuthResult>;
  completeTotpLogin(
    email: string,
    code: string,
    meta?: SessionMetadata,
  ): Promise<AuthResult>;
  refreshSession(
    refreshToken: string,
    meta?: SessionMetadata,
  ): Promise<AuthResult>;
  listSessions(userId: bigint): Promise<ActiveSessionRecord[]>;
  revokeSession(userId: bigint, sessionId: string): Promise<boolean>;
  logout(
    accessToken: string,
    userId?: bigint,
    sessionId?: string,
  ): Promise<void>;
  verifyEmail(token: string): Promise<boolean>;
  getMe(userId: bigint): Promise<User>;
  setupTotp(userId: bigint): Promise<TotpSetupResult>;
  verifyTotp(userId: bigint, code: string): Promise<boolean>;
  enableTotp(userId: bigint, code: string): Promise<boolean>;
  disableTotp(userId: bigint): Promise<boolean>;
  getUserByEmail(email: string): Promise<User>;
  resendVerification(email: string): Promise<void>;
  changePassword(
    email: string,
    oldPass: string,
    newPass: string,
  ): Promise<void>;
  promoteToAdmin(email: string): Promise<void>;
}
