import { Injectable, Inject } from '@nestjs/common';
import { ConfigType } from '@nestjs/config';
import * as jwt from 'jsonwebtoken';
import type { SignOptions } from 'jsonwebtoken';
import { appConfig } from '../config/app.config';
import {
  TokenServicePort,
  TokenPayload,
  RefreshTokenPayload,
} from '../../domain/ports/outbound/token.service.port';

interface DecodedJwtClaims extends jwt.JwtPayload {
  userId?: string;
  role?: string;
  type?: string;
  jti?: string;
  familyId?: string;
  sessionId?: string;
}

@Injectable()
export class JwtUtil implements TokenServicePort {
  private readonly secretKey: Buffer;
  private readonly expiration: string;
  private readonly refreshExpiration: string;

  constructor(
    @Inject(appConfig.KEY)
    private readonly config: ConfigType<typeof appConfig>,
  ) {
    const rawSecret = this.config.jwt.secret;
    try {
      this.secretKey = Buffer.from(rawSecret, 'base64');
    } catch {
      this.secretKey = Buffer.from(rawSecret, 'utf-8');
    }
    this.expiration = this.config.jwt.expiration;
    this.refreshExpiration = process.env.JWT_REFRESH_EXPIRATION || '7d';
  }

  generateToken(payload: TokenPayload): string {
    return jwt.sign(
      {
        sub: payload.email,
        role: payload.role,
        userId: payload.userId ? payload.userId.toString() : '0',
        type: 'access',
      },
      this.secretKey,
      {
        algorithm: 'HS256',
        expiresIn: this.expiration as SignOptions['expiresIn'],
      },
    );
  }

  verifyToken(token: string): TokenPayload | null {
    try {
      const decoded = jwt.verify(token, this.secretKey, {
        algorithms: ['HS256'],
      });
      if (typeof decoded === 'string') {
        return null;
      }
      const claims = decoded as DecodedJwtClaims;
      if (claims.type === 'refresh') {
        return null;
      }
      return {
        userId: BigInt(claims.userId || '0'),
        email: claims.sub || '',
        role: claims.role || 'USER',
      };
    } catch {
      return null;
    }
  }

  generateRefreshToken(payload: RefreshTokenPayload): string {
    return jwt.sign(
      {
        sub: payload.email,
        role: payload.role,
        userId: payload.userId ? payload.userId.toString() : '0',
        jti: payload.jti,
        familyId: payload.familyId,
        sessionId: payload.sessionId,
        type: 'refresh',
      },
      this.secretKey,
      {
        algorithm: 'HS256',
        expiresIn: this.refreshExpiration as SignOptions['expiresIn'],
      },
    );
  }

  verifyRefreshToken(token: string): RefreshTokenPayload | null {
    try {
      const decoded = jwt.verify(token, this.secretKey, {
        algorithms: ['HS256'],
      });
      if (typeof decoded === 'string') {
        return null;
      }
      const claims = decoded as DecodedJwtClaims;
      if (
        claims.type !== 'refresh' ||
        !claims.jti ||
        !claims.familyId ||
        !claims.sessionId
      ) {
        return null;
      }
      return {
        userId: BigInt(claims.userId || '0'),
        email: claims.sub || '',
        role: claims.role || 'USER',
        jti: claims.jti,
        familyId: claims.familyId,
        sessionId: claims.sessionId,
      };
    } catch {
      return null;
    }
  }

  getEmailFromToken(token: string): string | null {
    const payload = this.verifyToken(token);
    return payload ? payload.email : null;
  }
}
