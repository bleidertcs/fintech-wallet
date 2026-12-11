import { Controller, Get } from '@nestjs/common';
import { ApiTags, ApiOperation, ApiResponse } from '@nestjs/swagger';
import { resolveServiceVersion } from '../../../infrastructure/telemetry/tracing';

@ApiTags('Health')
@Controller('health')
export class HealthController {
  @Get()
  @ApiOperation({ summary: 'Liveness & Readiness Healthcheck' })
  @ApiResponse({ status: 200, description: 'Estado de salud OK' })
  check() {
    return {
      status: 'OK',
      service: 'worker-service',
      version: resolveServiceVersion(),
      timestamp: new Date().toISOString(),
    };
  }

  @Get('live')
  @ApiOperation({ summary: 'Liveness probe' })
  getLiveness() {
    return {
      status: 'ok',
      service: 'worker-service',
      version: resolveServiceVersion(),
      timestamp: new Date().toISOString(),
    };
  }

  @Get('ready')
  @ApiOperation({ summary: 'Readiness probe' })
  getReadiness() {
    return {
      status: 'ok',
      service: 'worker-service',
      version: resolveServiceVersion(),
      timestamp: new Date().toISOString(),
    };
  }

  @Get('startup')
  @ApiOperation({ summary: 'Startup probe' })
  getStartup() {
    return {
      status: 'ok',
      startupComplete: true,
      service: 'worker-service',
      version: resolveServiceVersion(),
    };
  }
}
