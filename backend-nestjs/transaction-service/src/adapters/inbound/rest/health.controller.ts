import { Controller, Get } from '@nestjs/common';
import { ApiTags, ApiOperation } from '@nestjs/swagger';
import { PrismaService } from '../../outbound/persistence/prisma.service';
import { resolveServiceVersion } from '../../../infrastructure/telemetry/tracing';

@ApiTags('Health')
@Controller('health')
export class HealthController {
  constructor(private readonly prisma: PrismaService) {}

  @Get()
  checkHealth() {
    return {
      status: 'UP',
      service: 'transaction-service',
      version: resolveServiceVersion(),
      timestamp: new Date().toISOString(),
    };
  }

  @Get('live')
  @ApiOperation({ summary: 'Liveness probe (Verifica proceso activo)' })
  getLiveness() {
    return {
      status: 'ok',
      service: 'transaction-service',
      version: resolveServiceVersion(),
      timestamp: new Date().toISOString(),
    };
  }

  @Get('ready')
  @ApiOperation({ summary: 'Readiness probe (Verifica conectividad DB)' })
  async getReadiness() {
    try {
      await this.prisma.$queryRaw`SELECT 1`;
      return {
        status: 'ok',
        database: 'connected',
        service: 'transaction-service',
        version: resolveServiceVersion(),
      };
    } catch (err: unknown) {
      return {
        status: 'error',
        database: err instanceof Error ? err.message : 'Unknown database error',
        service: 'transaction-service',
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
      service: 'transaction-service',
      version: resolveServiceVersion(),
    };
  }
}
