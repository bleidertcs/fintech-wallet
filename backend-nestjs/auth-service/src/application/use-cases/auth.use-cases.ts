import {
  Injectable,
  Inject,
  Optional,
  BadRequestException,
  NotFoundException,
  UnauthorizedException,
  HttpException,
  HttpStatus,
} from '@nestjs/common';
import * as bcrypt from 'bcrypt';
import { randomUUID } from 'crypto';
import { User } from '../../domain/entities/user.entity';
import {
  AuthServicePort,
  AuthResult,
  TotpSetupResult,
  SessionMetadata,
} from '../../domain/ports/inbound/auth.service.port';
import {
  USER_REPOSITORY_PORT,
  UserRepositoryPort,
} from '../../domain/ports/outbound/user.repository.port';
import {
  TOKEN_SERVICE_PORT,
  TokenServicePort,
} from '../../domain/ports/outbound/token.service.port';
import {
  EMAIL_SERVICE_PORT,
  EmailServicePort,
} from '../../domain/ports/outbound/email.service.port';
import {
  USER_PROFILE_CLIENT_PORT,
  UserProfileClientPort,
} from '../../domain/ports/outbound/user-profile.client.port';
import {
  CACHE_SERVICE_PORT,
  CacheServicePort,
  ActiveSessionRecord,
} from '../../domain/ports/outbound/cache.service.port';
import {
  SECURITY_ALERT_PORT,
  SecurityAlertPort,
} from '../../domain/ports/outbound/security-alert.port';
import { TotpUtil } from '../../infrastructure/security/totp.util';

const MAX_FAILED_LOGIN_ATTEMPTS = 5;
const LOCKOUT_WINDOW_SECONDS = 15 * 60;
const REFRESH_TTL_SECONDS = 7 * 24 * 60 * 60;

@Injectable()
export class AuthUseCases implements AuthServicePort {
  constructor(
    @Inject(USER_REPOSITORY_PORT)
    private readonly userRepository: UserRepositoryPort,
    @Inject(TOKEN_SERVICE_PORT)
    public readonly tokenService: TokenServicePort,
    @Inject(EMAIL_SERVICE_PORT)
    private readonly emailService: EmailServicePort,
    @Inject(USER_PROFILE_CLIENT_PORT)
    private readonly userProfileClient: UserProfileClientPort,
    @Optional()
    @Inject(CACHE_SERVICE_PORT)
    private readonly cacheService?: CacheServicePort,
    @Optional()
    @Inject(SECURITY_ALERT_PORT)
    private readonly securityAlert?: SecurityAlertPort,
  ) {}

  private async issueSessionTokens(
    user: User,
    meta?: SessionMetadata,
    existingSessionId?: string,
    existingFamilyId?: string,
  ): Promise<{ token: string; refreshToken: string; sessionId: string }> {
    const userId = user.id ?? BigInt(0);
    const sessionId = existingSessionId || randomUUID();
    const familyId = existingFamilyId || randomUUID();
    const jti = randomUUID();
    const nowIso = new Date().toISOString();

    const token = this.tokenService.generateToken({
      userId,
      email: user.email,
      role: user.role,
    });

    const refreshToken = this.tokenService.generateRefreshToken({
      userId,
      email: user.email,
      role: user.role,
      jti,
      familyId,
      sessionId,
    });

    await this.cacheService?.storeRefreshToken(
      jti,
      {
        userId: userId.toString(),
        email: user.email,
        role: user.role,
        familyId,
        sessionId,
        used: false,
      },
      REFRESH_TTL_SECONDS,
    );

    const existingSessions = existingSessionId
      ? await this.cacheService?.getUserSessions(userId.toString())
      : undefined;
    const previousSession = existingSessions?.find(
      (s) => s.sessionId === sessionId,
    );

    await this.cacheService?.saveSession(
      userId.toString(),
      {
        sessionId,
        familyId,
        userAgent: meta?.userAgent || previousSession?.userAgent || 'Unknown',
        ip: meta?.ip || previousSession?.ip || 'Unknown',
        createdAt: previousSession?.createdAt || nowIso,
        lastActiveAt: nowIso,
      },
      REFRESH_TTL_SECONDS,
    );

    return { token, refreshToken, sessionId };
  }

  private async handleFailedLogin(
    normalizedEmail: string,
    user: User | null,
    meta?: SessionMetadata,
  ): Promise<never> {
    const attempts =
      (await this.cacheService?.incrementLoginAttempts(
        normalizedEmail,
        LOCKOUT_WINDOW_SECONDS,
      )) ?? 0;

    if (attempts >= MAX_FAILED_LOGIN_ATTEMPTS) {
      await this.cacheService?.lockAccount(
        normalizedEmail,
        LOCKOUT_WINDOW_SECONDS,
      );
      await this.securityAlert?.publishSecurityAlert({
        type: 'ACCOUNT_LOCKED_BRUTE_FORCE',
        email: normalizedEmail,
        userId: user?.id?.toString(),
        ip: meta?.ip,
        userAgent: meta?.userAgent,
        occurredAt: new Date().toISOString(),
        details: `Account temporarily locked after ${attempts} failed login attempts`,
      });
      throw new HttpException(
        'Too many failed login attempts. Account locked for 15 minutes.',
        HttpStatus.TOO_MANY_REQUESTS,
      );
    }

    throw new BadRequestException('Invalid credentials');
  }

  async register(
    email: string,
    password: string,
    name?: string,
  ): Promise<User> {
    const normalizedEmail = email.toLowerCase().trim();
    const existing = await this.userRepository.findByEmail(normalizedEmail);
    if (existing) {
      throw new BadRequestException('Email already registered');
    }

    const hashedPassword = await bcrypt.hash(password, 10);
    const verificationToken = randomUUID();

    const user = new User({
      email: normalizedEmail,
      password: hashedPassword,
      role: 'USER',
      verified: false,
      verificationToken,
      totpEnabled: false,
    });

    const savedUser = await this.userRepository.save(user);

    await this.emailService.sendVerificationEmail(
      savedUser.email,
      verificationToken,
    );

    if (savedUser.id) {
      await this.userProfileClient.createUserProfile(
        savedUser.id,
        name || '',
        savedUser.email,
      );
    }

    return savedUser;
  }

  async login(
    email: string,
    password: string,
    meta?: SessionMetadata,
  ): Promise<AuthResult> {
    const normalizedEmail = email ? email.toLowerCase().trim() : '';

    const lockTtl =
      (await this.cacheService?.getAccountLockTtl(normalizedEmail)) ?? 0;
    if (lockTtl > 0) {
      throw new HttpException(
        'Too many failed login attempts. Account locked for 15 minutes.',
        HttpStatus.TOO_MANY_REQUESTS,
      );
    }

    const user = await this.userRepository.findByEmail(normalizedEmail);
    if (!user) {
      return this.handleFailedLogin(normalizedEmail, null, meta);
    }

    const passwordMatch = await bcrypt.compare(password, user.password);
    if (!passwordMatch) {
      return this.handleFailedLogin(normalizedEmail, user, meta);
    }

    await this.cacheService?.resetLoginAttempts(normalizedEmail);

    if (user.totpEnabled) {
      return {
        user,
        requiresTotp: true,
      };
    }

    const { token, refreshToken, sessionId } = await this.issueSessionTokens(
      user,
      meta,
    );

    return {
      token,
      refreshToken,
      sessionId,
      user,
      requiresTotp: false,
    };
  }

  async completeTotpLogin(
    email: string,
    code: string,
    meta?: SessionMetadata,
  ): Promise<AuthResult> {
    const user = await this.getUserByEmail(email);
    await this.verifyTotp(user.id!, code);
    const { token, refreshToken, sessionId } = await this.issueSessionTokens(
      user,
      meta,
    );

    return {
      token,
      refreshToken,
      sessionId,
      user,
      requiresTotp: false,
    };
  }

  async refreshSession(
    refreshToken: string,
    meta?: SessionMetadata,
  ): Promise<AuthResult> {
    const payload = this.tokenService.verifyRefreshToken(refreshToken);
    if (!payload) {
      throw new UnauthorizedException('Invalid or expired refresh token');
    }

    const familyRevoked = await this.cacheService?.isRefreshFamilyRevoked(
      payload.familyId,
    );
    if (familyRevoked) {
      throw new UnauthorizedException('Refresh token family has been revoked');
    }

    const storedRecord = await this.cacheService?.getRefreshToken(payload.jti);
    if (!storedRecord || storedRecord.used) {
      await this.cacheService?.revokeRefreshFamily(
        payload.familyId,
        REFRESH_TTL_SECONDS,
      );
      await this.cacheService?.revokeSession(
        payload.userId.toString(),
        payload.sessionId,
      );
      await this.securityAlert?.publishSecurityAlert({
        type: 'REFRESH_TOKEN_REUSE_DETECTED',
        email: payload.email,
        userId: payload.userId.toString(),
        ip: meta?.ip,
        userAgent: meta?.userAgent,
        occurredAt: new Date().toISOString(),
        details: `Refresh token reuse detected for session ${payload.sessionId}`,
      });
      throw new UnauthorizedException(
        'Refresh token reuse detected; session revoked',
      );
    }

    await this.cacheService?.markRefreshTokenUsed(
      payload.jti,
      REFRESH_TTL_SECONDS,
    );

    const user = await this.getMe(payload.userId);
    const rotated = await this.issueSessionTokens(
      user,
      meta,
      payload.sessionId,
      payload.familyId,
    );

    return {
      token: rotated.token,
      refreshToken: rotated.refreshToken,
      sessionId: rotated.sessionId,
      user,
      requiresTotp: false,
    };
  }

  async listSessions(userId: bigint): Promise<ActiveSessionRecord[]> {
    return (await this.cacheService?.getUserSessions(userId.toString())) ?? [];
  }

  async revokeSession(userId: bigint, sessionId: string): Promise<boolean> {
    const familyId = await this.cacheService?.revokeSession(
      userId.toString(),
      sessionId,
    );
    if (familyId) {
      await this.cacheService?.revokeRefreshFamily(
        familyId,
        REFRESH_TTL_SECONDS,
      );
      return true;
    }
    return false;
  }

  async logout(
    accessToken: string,
    userId?: bigint,
    sessionId?: string,
  ): Promise<void> {
    if (accessToken) {
      await this.cacheService?.addToBlacklist(accessToken, 3600);
    }
    if (userId && sessionId) {
      await this.revokeSession(userId, sessionId);
    }
  }

  async verifyEmail(token: string): Promise<boolean> {
    const user = await this.userRepository.findByVerificationToken(token);
    if (!user) {
      throw new BadRequestException('Token de verificacion invalido');
    }

    user.verifyEmail();
    await this.userRepository.update(user);
    return true;
  }

  async getMe(userId: bigint): Promise<User> {
    const user = await this.userRepository.findById(userId);
    if (!user) {
      throw new NotFoundException('User not found');
    }
    return user;
  }

  async setupTotp(userId: bigint): Promise<TotpSetupResult> {
    const user = await this.userRepository.findById(userId);
    if (!user) {
      throw new NotFoundException('User not found');
    }

    const secret = TotpUtil.generateSecret();
    user.enableTotp(secret);
    await this.userRepository.update(user);

    const otpAuthUri = TotpUtil.buildOtpAuthUri(secret, user.email);
    const qrCodeUrl = await TotpUtil.generateQrCodeUrl(otpAuthUri);

    return {
      secret,
      qrCodeUrl,
    };
  }

  async verifyTotp(userId: bigint, code: string): Promise<boolean> {
    const user = await this.userRepository.findById(userId);
    if (!user || !user.totpSecret) {
      throw new BadRequestException('2FA is not enabled for this user');
    }

    const isValid = TotpUtil.verifyCode(user.totpSecret, code);
    if (!isValid) {
      throw new BadRequestException('Codigo 2FA invalido');
    }

    return true;
  }

  async enableTotp(userId: bigint, code: string): Promise<boolean> {
    const user = await this.userRepository.findById(userId);
    if (!user || !user.totpSecret) {
      throw new BadRequestException('Setup 2FA first');
    }

    const isValid = TotpUtil.verifyCode(user.totpSecret, code);
    if (!isValid) {
      throw new BadRequestException('Codigo invalido. Intenta de nuevo.');
    }

    user.enableTotp(user.totpSecret);
    await this.userRepository.update(user);
    return true;
  }

  async disableTotp(userId: bigint): Promise<boolean> {
    const user = await this.userRepository.findById(userId);
    if (!user) {
      throw new NotFoundException('User not found');
    }

    user.disableTotp();
    await this.userRepository.update(user);
    return true;
  }

  async getUserByEmail(email: string): Promise<User> {
    const user = await this.userRepository.findByEmail(
      email.toLowerCase().trim(),
    );
    if (!user) {
      throw new NotFoundException('User not found');
    }
    return user;
  }

  async resendVerification(email: string): Promise<void> {
    const user = await this.getUserByEmail(email);
    if (user.verified) {
      throw new BadRequestException('El email ya esta verificado');
    }
    const token = randomUUID();
    user.updateVerificationToken(token);
    await this.userRepository.update(user);
    await this.emailService.sendVerificationEmail(user.email, token);
  }

  async changePassword(
    email: string,
    oldPass: string,
    newPass: string,
  ): Promise<void> {
    const user = await this.getUserByEmail(email);
    const match = await bcrypt.compare(oldPass, user.password);
    if (!match) {
      throw new BadRequestException('Contrasena actual incorrecta');
    }
    const newHash = await bcrypt.hash(newPass, 10);
    const updatedUser = new User({
      id: user.id,
      email: user.email,
      password: newHash,
      role: user.role,
      verified: user.verified,
      verificationToken: user.verificationToken,
      totpSecret: user.totpSecret,
      totpEnabled: user.totpEnabled,
    });
    await this.userRepository.update(updatedUser);
  }

  async promoteToAdmin(email: string): Promise<void> {
    const user = await this.getUserByEmail(email);
    const updatedUser = new User({
      id: user.id,
      email: user.email,
      password: user.password,
      role: 'ADMIN',
      verified: user.verified,
      verificationToken: user.verificationToken,
      totpSecret: user.totpSecret,
      totpEnabled: user.totpEnabled,
    });
    await this.userRepository.update(updatedUser);
  }
}
