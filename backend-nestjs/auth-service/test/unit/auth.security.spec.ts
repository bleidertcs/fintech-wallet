import {
  BadRequestException,
  ExecutionContext,
  ForbiddenException,
  HttpException,
  HttpStatus,
  UnauthorizedException,
} from '@nestjs/common';
import { Reflector } from '@nestjs/core';
import * as bcrypt from 'bcrypt';
import { AuthUseCases } from '../../src/application/use-cases/auth.use-cases';
import { User } from '../../src/domain/entities/user.entity';
import { UserRepositoryPort } from '../../src/domain/ports/outbound/user.repository.port';
import {
  RefreshTokenPayload,
  TokenServicePort,
} from '../../src/domain/ports/outbound/token.service.port';
import { EmailServicePort } from '../../src/domain/ports/outbound/email.service.port';
import { UserProfileClientPort } from '../../src/domain/ports/outbound/user-profile.client.port';
import {
  ActiveSessionRecord,
  CacheServicePort,
  RefreshTokenRecord,
} from '../../src/domain/ports/outbound/cache.service.port';
import { SecurityAlertPort } from '../../src/domain/ports/outbound/security-alert.port';
import { RolesGuard } from '../../src/adapters/inbound/rest/guards/roles.guard';

describe('Auth Security Hardening (Brute-Force, Refresh Rotation, RBAC, Sessions)', () => {
  let useCases: AuthUseCases;
  let findByEmailMock: jest.Mock;
  let findByIdMock: jest.Mock;
  let generateTokenMock: jest.Mock;
  let generateRefreshTokenMock: jest.Mock;
  let verifyRefreshTokenMock: jest.Mock;
  let incrementLoginAttemptsMock: jest.Mock;
  let resetLoginAttemptsMock: jest.Mock;
  let lockAccountMock: jest.Mock;
  let getAccountLockTtlMock: jest.Mock;
  let storeRefreshTokenMock: jest.Mock;
  let getRefreshTokenMock: jest.Mock;
  let markRefreshTokenUsedMock: jest.Mock;
  let revokeRefreshFamilyMock: jest.Mock;
  let isRefreshFamilyRevokedMock: jest.Mock;
  let saveSessionMock: jest.Mock;
  let getUserSessionsMock: jest.Mock;
  let revokeSessionMock: jest.Mock;
  let publishSecurityAlertMock: jest.Mock;
  let passwordHash: string;

  beforeAll(async () => {
    passwordHash = await bcrypt.hash('CorrectPass123!', 4);
  });

  beforeEach(() => {
    findByEmailMock = jest.fn();
    findByIdMock = jest.fn();
    generateTokenMock = jest.fn().mockReturnValue('access-jwt');
    generateRefreshTokenMock = jest.fn().mockReturnValue('refresh-jwt');
    verifyRefreshTokenMock = jest.fn();

    incrementLoginAttemptsMock = jest.fn().mockResolvedValue(1);
    resetLoginAttemptsMock = jest.fn().mockResolvedValue(undefined);
    lockAccountMock = jest.fn().mockResolvedValue(undefined);
    getAccountLockTtlMock = jest.fn().mockResolvedValue(0);
    storeRefreshTokenMock = jest.fn().mockResolvedValue(undefined);
    getRefreshTokenMock = jest.fn();
    markRefreshTokenUsedMock = jest.fn().mockResolvedValue(undefined);
    revokeRefreshFamilyMock = jest.fn().mockResolvedValue(undefined);
    isRefreshFamilyRevokedMock = jest.fn().mockResolvedValue(false);
    saveSessionMock = jest.fn().mockResolvedValue(undefined);
    getUserSessionsMock = jest.fn().mockResolvedValue([]);
    revokeSessionMock = jest.fn().mockResolvedValue('fam-1');
    publishSecurityAlertMock = jest.fn().mockResolvedValue(undefined);

    const mockUserRepo: UserRepositoryPort = {
      findByEmail: findByEmailMock,
      findById: findByIdMock,
      findByVerificationToken: jest.fn(),
      save: jest.fn(),
      update: jest.fn(),
    };

    const mockTokenService: TokenServicePort = {
      generateToken: generateTokenMock,
      verifyToken: jest.fn(),
      generateRefreshToken: generateRefreshTokenMock,
      verifyRefreshToken: verifyRefreshTokenMock,
    };

    const mockEmailService: EmailServicePort = {
      sendVerificationEmail: jest.fn(),
    };

    const mockProfileClient: UserProfileClientPort = {
      createUserProfile: jest.fn(),
    };

    const mockCache: CacheServicePort = {
      addToBlacklist: jest.fn(),
      isBlacklisted: jest.fn(),
      incrementLoginAttempts: incrementLoginAttemptsMock,
      resetLoginAttempts: resetLoginAttemptsMock,
      lockAccount: lockAccountMock,
      getAccountLockTtl: getAccountLockTtlMock,
      storeRefreshToken: storeRefreshTokenMock,
      getRefreshToken: getRefreshTokenMock,
      markRefreshTokenUsed: markRefreshTokenUsedMock,
      revokeRefreshFamily: revokeRefreshFamilyMock,
      isRefreshFamilyRevoked: isRefreshFamilyRevokedMock,
      saveSession: saveSessionMock,
      getUserSessions: getUserSessionsMock,
      revokeSession: revokeSessionMock,
    };

    const mockAlertPort: SecurityAlertPort = {
      publishSecurityAlert: publishSecurityAlertMock,
    };

    useCases = new AuthUseCases(
      mockUserRepo,
      mockTokenService,
      mockEmailService,
      mockProfileClient,
      mockCache,
      mockAlertPort,
    );
  });

  it('locks account and publishes security alert on 5th failed login attempt', async () => {
    const user = new User({
      id: BigInt(10),
      email: 'alice@example.com',
      password: passwordHash,
      role: 'USER',
      verified: true,
    });
    findByEmailMock.mockResolvedValue(user);

    incrementLoginAttemptsMock.mockResolvedValueOnce(1);
    await expect(useCases.login('alice@example.com', 'wrong')).rejects.toThrow(
      BadRequestException,
    );

    incrementLoginAttemptsMock.mockResolvedValueOnce(5);
    await expect(
      useCases.login('alice@example.com', 'wrong', {
        ip: '10.0.0.5',
        userAgent: 'TestAgent',
      }),
    ).rejects.toMatchObject({
      status: HttpStatus.TOO_MANY_REQUESTS,
    });

    expect(lockAccountMock).toHaveBeenCalledWith('alice@example.com', 900);
    expect(publishSecurityAlertMock).toHaveBeenCalledWith(
      expect.objectContaining({
        type: 'ACCOUNT_LOCKED_BRUTE_FORCE',
        email: 'alice@example.com',
        ip: '10.0.0.5',
      }),
    );
  });

  it('rejects login with 429 when account lock TTL is active', async () => {
    getAccountLockTtlMock.mockResolvedValue(600);

    await expect(
      useCases.login('alice@example.com', 'CorrectPass123!'),
    ).rejects.toBeInstanceOf(HttpException);
    expect(findByEmailMock).not.toHaveBeenCalled();
  });

  it('resets attempts, issues refresh token and saves active session on valid login', async () => {
    const user = new User({
      id: BigInt(10),
      email: 'alice@example.com',
      password: passwordHash,
      role: 'USER',
      verified: true,
    });
    findByEmailMock.mockResolvedValue(user);

    const res = await useCases.login('alice@example.com', 'CorrectPass123!', {
      ip: '192.168.1.20',
      userAgent: 'Chrome/130',
    });

    expect(resetLoginAttemptsMock).toHaveBeenCalledWith('alice@example.com');
    expect(res.token).toBe('access-jwt');
    expect(res.refreshToken).toBe('refresh-jwt');
    expect(res.sessionId).toBeTruthy();
    expect(storeRefreshTokenMock).toHaveBeenCalledTimes(1);
    expect(saveSessionMock).toHaveBeenCalledTimes(1);
  });

  it('rotates refresh token on valid refresh request', async () => {
    const payload: RefreshTokenPayload = {
      userId: BigInt(10),
      email: 'alice@example.com',
      role: 'USER',
      jti: 'jti-1',
      familyId: 'fam-1',
      sessionId: 'sess-1',
    };
    const stored: RefreshTokenRecord = {
      userId: '10',
      email: 'alice@example.com',
      role: 'USER',
      familyId: 'fam-1',
      sessionId: 'sess-1',
      used: false,
    };
    const user = new User({
      id: BigInt(10),
      email: 'alice@example.com',
      password: passwordHash,
      role: 'USER',
      verified: true,
    });

    verifyRefreshTokenMock.mockReturnValue(payload);
    getRefreshTokenMock.mockResolvedValue(stored);
    findByIdMock.mockResolvedValue(user);

    const res = await useCases.refreshSession('old-refresh', {
      ip: '192.168.1.20',
      userAgent: 'Chrome/130',
    });

    expect(markRefreshTokenUsedMock).toHaveBeenCalledWith('jti-1', 604800);
    expect(storeRefreshTokenMock).toHaveBeenCalledTimes(1);
    expect(res.token).toBe('access-jwt');
    expect(res.refreshToken).toBe('refresh-jwt');
    expect(res.sessionId).toBe('sess-1');
  });

  it('revokes entire token family and alerts when refresh token reuse is detected', async () => {
    const payload: RefreshTokenPayload = {
      userId: BigInt(10),
      email: 'alice@example.com',
      role: 'USER',
      jti: 'jti-reused',
      familyId: 'fam-compromised',
      sessionId: 'sess-1',
    };
    const stored: RefreshTokenRecord = {
      userId: '10',
      email: 'alice@example.com',
      role: 'USER',
      familyId: 'fam-compromised',
      sessionId: 'sess-1',
      used: true,
    };

    verifyRefreshTokenMock.mockReturnValue(payload);
    getRefreshTokenMock.mockResolvedValue(stored);

    await expect(
      useCases.refreshSession('reused-refresh', { ip: '203.0.113.5' }),
    ).rejects.toThrow(UnauthorizedException);

    expect(revokeRefreshFamilyMock).toHaveBeenCalledWith(
      'fam-compromised',
      604800,
    );
    expect(revokeSessionMock).toHaveBeenCalledWith('10', 'sess-1');
    expect(publishSecurityAlertMock).toHaveBeenCalledWith(
      expect.objectContaining({
        type: 'REFRESH_TOKEN_REUSE_DETECTED',
        email: 'alice@example.com',
      }),
    );
  });

  it('lists and revokes active user sessions', async () => {
    const sessions: ActiveSessionRecord[] = [
      {
        sessionId: 'sess-1',
        familyId: 'fam-1',
        userAgent: 'Firefox',
        ip: '127.0.0.1',
        createdAt: '2026-12-15T10:00:00.000Z',
        lastActiveAt: '2026-12-15T10:05:00.000Z',
      },
    ];
    getUserSessionsMock.mockResolvedValue(sessions);

    const listed = await useCases.listSessions(BigInt(10));
    expect(listed).toEqual(sessions);

    const revoked = await useCases.revokeSession(BigInt(10), 'sess-1');
    expect(revoked).toBe(true);
    expect(revokeSessionMock).toHaveBeenCalledWith('10', 'sess-1');
    expect(revokeRefreshFamilyMock).toHaveBeenCalledWith('fam-1', 604800);
  });

  it('enforces RBAC roles via RolesGuard', () => {
    const reflector = {
      getAllAndOverride: jest.fn().mockReturnValue(['ADMIN']),
    } as unknown as Reflector;
    const guard = new RolesGuard(reflector);

    const buildContext = (role: string): ExecutionContext =>
      ({
        getHandler: () => ({}),
        getClass: () => ({}),
        switchToHttp: () => ({
          getRequest: () => ({ user: { role } }),
        }),
      }) as unknown as ExecutionContext;

    expect(guard.canActivate(buildContext('ADMIN'))).toBe(true);
    expect(() => guard.canActivate(buildContext('USER'))).toThrow(
      ForbiddenException,
    );
  });
});
