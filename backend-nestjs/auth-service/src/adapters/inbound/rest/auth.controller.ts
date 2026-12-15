import {
  Controller,
  Post,
  Get,
  Put,
  Delete,
  Body,
  Query,
  Param,
  Req,
  Res,
  Inject,
  HttpCode,
  HttpStatus,
  UseGuards,
} from '@nestjs/common';
import {
  ApiTags,
  ApiOperation,
  ApiResponse,
  ApiBearerAuth,
} from '@nestjs/swagger';
import { Throttle } from '@nestjs/throttler';
import { Request, Response } from 'express';
import {
  AUTH_SERVICE_PORT,
  AuthServicePort,
  SessionMetadata,
} from '../../../domain/ports/inbound/auth.service.port';
import { TokenPayload } from '../../../domain/ports/outbound/token.service.port';
import {
  RegisterRequestDto,
  LoginRequestDto,
  TotpVerifyRequestDto,
  ChangePasswordRequestDto,
  RefreshTokenRequestDto,
  AuthResponseDto,
  TotpSetupResponseDto,
} from './dto';
import { JwtAuthGuard } from './guards/jwt-auth.guard';
import { RolesGuard } from './guards/roles.guard';
import { Roles } from './decorators/roles.decorator';

type AuthenticatedRequest = Request & { user?: TokenPayload };

@ApiTags('Auth')
@Controller('auth')
export class AuthController {
  constructor(
    @Inject(AUTH_SERVICE_PORT)
    private readonly authService: AuthServicePort,
  ) {}

  private extractMeta(req: Request): SessionMetadata {
    const forwardedFor = req.headers['x-forwarded-for'];
    const ip =
      typeof forwardedFor === 'string'
        ? forwardedFor.split(',')[0].trim()
        : req.ip || 'Unknown';
    const ua = req.headers['user-agent'];
    return {
      ip,
      userAgent: typeof ua === 'string' ? ua : 'Unknown',
    };
  }

  @Get('health')
  @ApiOperation({ summary: 'Healthcheck para Ingress' })
  getHealth() {
    return {
      status: 'OK',
      service: 'auth-service',
      timestamp: new Date().toISOString(),
    };
  }

  @Post('register')
  @ApiOperation({ summary: 'Registro de nuevo usuario' })
  @ApiResponse({ status: 201, type: AuthResponseDto })
  async register(
    @Body() request: RegisterRequestDto,
  ): Promise<AuthResponseDto> {
    const user = await this.authService.register(
      request.email,
      request.password,
      request.name,
    );
    return {
      token: null,
      refreshToken: null,
      sessionId: null,
      email: user.email,
      role: user.role,
      verified: user.verified,
      totpEnabled: user.totpEnabled,
      totpRequired: false,
    };
  }

  @Post('login')
  @HttpCode(HttpStatus.OK)
  @Throttle({ default: { limit: 10, ttl: 60000 } })
  @ApiOperation({
    summary: 'Inicio de sesión con bloqueo anti-brute-force y 2FA opcional',
  })
  @ApiResponse({ status: 200, type: AuthResponseDto })
  async login(
    @Body() request: LoginRequestDto,
    @Req() req: Request,
  ): Promise<AuthResponseDto> {
    const result = await this.authService.login(
      request.email,
      request.password,
      this.extractMeta(req),
    );
    return {
      token: result.token || null,
      refreshToken: result.refreshToken || null,
      sessionId: result.sessionId || null,
      email: result.user.email,
      role: result.user.role,
      verified: result.user.verified,
      totpEnabled: result.user.totpEnabled,
      totpRequired: !!result.requiresTotp,
    };
  }

  @Post('verify-totp')
  @HttpCode(HttpStatus.OK)
  @Throttle({ default: { limit: 10, ttl: 60000 } })
  @ApiOperation({ summary: 'Verificación 2FA TOTP para login' })
  @ApiResponse({ status: 200, type: AuthResponseDto })
  async verifyTotp(
    @Body() request: TotpVerifyRequestDto,
    @Req() req: Request,
  ): Promise<AuthResponseDto> {
    const result = await this.authService.completeTotpLogin(
      request.email,
      request.code,
      this.extractMeta(req),
    );

    return {
      token: result.token || null,
      refreshToken: result.refreshToken || null,
      sessionId: result.sessionId || null,
      email: result.user.email,
      role: result.user.role,
      verified: result.user.verified,
      totpEnabled: true,
      totpRequired: false,
    };
  }

  @Post('refresh')
  @HttpCode(HttpStatus.OK)
  @Throttle({ default: { limit: 15, ttl: 60000 } })
  @ApiOperation({ summary: 'Rotación de Refresh Token JWT' })
  @ApiResponse({ status: 200, type: AuthResponseDto })
  async refresh(
    @Body() request: RefreshTokenRequestDto,
    @Req() req: Request,
  ): Promise<AuthResponseDto> {
    const result = await this.authService.refreshSession(
      request.refreshToken,
      this.extractMeta(req),
    );
    return {
      token: result.token || null,
      refreshToken: result.refreshToken || null,
      sessionId: result.sessionId || null,
      email: result.user.email,
      role: result.user.role,
      verified: result.user.verified,
      totpEnabled: result.user.totpEnabled,
      totpRequired: false,
    };
  }

  @Post('logout')
  @HttpCode(HttpStatus.OK)
  @UseGuards(JwtAuthGuard)
  @ApiBearerAuth()
  @ApiOperation({ summary: 'Cerrar sesión y revocar token/sesión' })
  async logout(
    @Req() req: AuthenticatedRequest,
    @Body() body?: { sessionId?: string },
  ) {
    const authHeader = req.headers['authorization'];
    const token =
      typeof authHeader === 'string' && authHeader.startsWith('Bearer ')
        ? authHeader.substring(7)
        : '';
    await this.authService.logout(token, req.user?.userId, body?.sessionId);
    return { message: 'Logged out successfully' };
  }

  @Get('sessions')
  @UseGuards(JwtAuthGuard)
  @ApiBearerAuth()
  @ApiOperation({ summary: 'Listar sesiones activas del usuario autenticado' })
  async getSessions(@Req() req: AuthenticatedRequest) {
    const userId = req.user?.userId ?? BigInt(0);
    return this.authService.listSessions(userId);
  }

  @Delete('sessions/:sessionId')
  @UseGuards(JwtAuthGuard)
  @ApiBearerAuth()
  @ApiOperation({ summary: 'Revocar una sesión activa específica' })
  async revokeSession(
    @Req() req: AuthenticatedRequest,
    @Param('sessionId') sessionId: string,
  ) {
    const userId = req.user?.userId ?? BigInt(0);
    const revoked = await this.authService.revokeSession(userId, sessionId);
    return { revoked, sessionId };
  }

  @Get('verify-email')
  @ApiOperation({ summary: 'Verificación de cuenta por email con redirección' })
  async verifyEmail(
    @Query('token') token: string,
    @Req() req: Request,
    @Res() res: Response,
  ) {
    const frontendUrl = process.env.APP_FRONTEND_URL || 'http://localhost';
    try {
      await this.authService.verifyEmail(token);
      const acceptsJson = req.headers['accept']?.includes('application/json');
      if (acceptsJson) {
        return res
          .status(HttpStatus.OK)
          .json({ message: 'Email verified successfully', verified: true });
      }
      return res.redirect(
        `${frontendUrl}/verify?token=${token}&status=success`,
      );
    } catch (error: unknown) {
      const acceptsJson = req.headers['accept']?.includes('application/json');
      if (acceptsJson) {
        const message =
          error instanceof Error ? error.message : 'Verification failed';
        return res.status(HttpStatus.BAD_REQUEST).json({
          message,
          verified: false,
        });
      }
      return res.redirect(`${frontendUrl}/verify?token=${token}&status=error`);
    }
  }

  @Post('setup-totp')
  @HttpCode(HttpStatus.OK)
  @ApiOperation({ summary: 'Inicialización de 2FA TOTP' })
  @ApiResponse({ status: 200, type: TotpSetupResponseDto })
  async setupTotp(
    @Body() body: { email: string },
  ): Promise<TotpSetupResponseDto> {
    const user = await this.authService.getUserByEmail(body.email);
    const result = await this.authService.setupTotp(user.id!);
    return {
      secret: result.secret,
      otpAuthUri: `otpauth://totp/FinTechWallet:${user.email}?secret=${result.secret}&issuer=FinTechWallet&digits=6&period=30`,
      qrCodeUrl: result.qrCodeUrl,
    };
  }

  @Post('enable-totp')
  @HttpCode(HttpStatus.OK)
  @ApiOperation({ summary: 'Habilitar 2FA TOTP' })
  async enableTotp(@Body() request: TotpVerifyRequestDto) {
    const user = await this.authService.getUserByEmail(request.email);
    await this.authService.enableTotp(user.id!, request.code);
    return { message: '2FA enabled' };
  }

  @Post('disable-totp')
  @HttpCode(HttpStatus.OK)
  @ApiOperation({ summary: 'Deshabilitar 2FA TOTP' })
  async disableTotp(@Body() body: { email: string }) {
    const user = await this.authService.getUserByEmail(body.email);
    await this.authService.disableTotp(user.id!);
    return { message: '2FA disabled' };
  }

  @Get('me')
  @ApiOperation({ summary: 'Obtener información del usuario autenticado' })
  @ApiResponse({ status: 200, type: AuthResponseDto })
  async getMe(@Query('email') email: string): Promise<AuthResponseDto> {
    const user = await this.authService.getUserByEmail(email);
    return {
      token: null,
      email: user.email,
      role: user.role,
      verified: user.verified,
      totpEnabled: user.totpEnabled,
      totpRequired: false,
    };
  }

  @Post('resend-verification')
  @HttpCode(HttpStatus.OK)
  @ApiOperation({ summary: 'Reenviar email de verificación' })
  async resendVerification(@Body() body: { email: string }) {
    await this.authService.resendVerification(body.email);
    return { message: 'Verification email sent' };
  }

  @Put('change-password')
  @ApiOperation({ summary: 'Cambiar contraseña' })
  async changePassword(@Body() request: ChangePasswordRequestDto) {
    await this.authService.changePassword(
      request.email,
      request.oldPassword,
      request.newPassword,
    );
    return { message: 'Password changed successfully' };
  }

  @Put('promote-admin')
  @UseGuards(JwtAuthGuard, RolesGuard)
  @Roles('ADMIN')
  @ApiBearerAuth()
  @ApiOperation({ summary: 'Promover usuario a Administrador (Solo ADMIN)' })
  async promoteAdmin(@Body() body: { email: string }) {
    await this.authService.promoteToAdmin(body.email);
    return { message: 'User promoted to admin' };
  }
}
