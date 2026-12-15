import { Controller, Get } from '@nestjs/common';
import { ApiTags, ApiOperation } from '@nestjs/swagger';
import { PrismaService } from '../../outbound/persistence/prisma.service';
import { resolveServiceVersion } from '../../../infrastructure/telemetry/tracing';

@ApiTags('Health')
@Controller('health')
export class HealthController {
  constructor(private readonly prisma: PrismaService) {}

  @Get('live')
  @ApiOperation({
    summary:
      'Liveness probe (Verifica que el proceso esté activo sin depender de DB)',
  })
  getLiveness() {
    return {
      status: 'ok',
      service: 'user-service',
      version: resolveServiceVersion(),
      timestamp: new Date().toISOString(),
    };
  }

  @Get('ready')
  @ApiOperation({
    summary: 'Readiness probe (Verifica conectividad con PostgreSQL Prisma)',
  })
  async getReadiness() {
    try {
      await this.prisma.$queryRaw`SELECT 1`;
      return {
        status: 'ok',
        database: 'connected',
        service: 'user-service',
        version: resolveServiceVersion(),
      };
    } catch (err: unknown) {
      return {
        status: 'error',
        database: err instanceof Error ? err.message : 'Unknown database error',
        service: 'user-service',
        version: resolveServiceVersion(),
      };
    }
  }

  @Get('startup')
  @ApiOperation({ summary: 'Startup probe (Verifica inicialización completa)' })
  getStartup() {
    return {
      status: 'ok',
      startupComplete: true,
      service: 'user-service',
      version: resolveServiceVersion(),
    };
  }
}
