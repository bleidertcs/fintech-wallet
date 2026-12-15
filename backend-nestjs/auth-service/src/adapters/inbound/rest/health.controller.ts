import { Controller, Get } from '@nestjs/common';
import { ApiTags, ApiOperation } from '@nestjs/swagger';
import { SkipThrottle } from '@nestjs/throttler';
import { PrismaService } from '../../outbound/persistence/prisma.service';
import { resolveServiceVersion } from '../../../infrastructure/telemetry/tracing';

@ApiTags('Health')
@SkipThrottle()
@Controller('health')
export class HealthController {
  constructor(private readonly prisma: PrismaService) {}

  @Get()
  @ApiOperation({ summary: 'Root health check' })
  check() {
    return this.getLiveness();
  }

  @Get('live')
  @ApiOperation({ summary: 'Liveness probe' })
  getLiveness() {
    return {
      status: 'ok',
      service: 'auth-service',
      version: resolveServiceVersion(),
      timestamp: new Date().toISOString(),
    };
  }

  @Get('ready')
  @ApiOperation({ summary: 'Readiness probe' })
  async getReadiness() {
    try {
      await this.prisma.$queryRaw`SELECT 1`;
      return {
        status: 'ok',
        database: 'connected',
        service: 'auth-service',
        version: resolveServiceVersion(),
      };
    } catch (err: unknown) {
      return {
        status: 'error',
        database: err instanceof Error ? err.message : String(err),
        service: 'auth-service',
        version: resolveServiceVersion(),
      };
    }
  }

  @Get('startup')
  @ApiOperation({ summary: 'Startup probe' })
  getStartup() {
    return {
      status: 'ok',
      startupComplete: true,
      service: 'auth-service',
      version: resolveServiceVersion(),
    };
  }
}
