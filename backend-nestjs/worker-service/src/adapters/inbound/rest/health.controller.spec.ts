import { Test, TestingModule } from '@nestjs/testing';
import { HealthController } from './health.controller';
import { resolveServiceVersion } from '../../../infrastructure/telemetry/tracing';

describe('HealthController', () => {
  let controller: HealthController;

  beforeEach(async () => {
    const module: TestingModule = await Test.createTestingModule({
      controllers: [HealthController],
    }).compile();

    controller = module.get<HealthController>(HealthController);
  });

  it('should be defined', () => {
    expect(controller).toBeDefined();
  });

  it('should return health check status', () => {
    const res = controller.check();
    expect(res.status).toBe('OK');
    expect(res.service).toBe('worker-service');
    expect(res.timestamp).toBeDefined();
  });

  it('should expose live, ready and startup endpoints uniformly with version', () => {
    process.env.OTEL_SERVICE_VERSION = '2.1.0';
    const live = controller.getLiveness();
    const ready = controller.getReadiness();
    const startup = controller.getStartup();
    delete process.env.OTEL_SERVICE_VERSION;
    expect(live.service).toBe('worker-service');
    expect(live.version).toBe('2.1.0');
    expect(ready.version).toBe('2.1.0');
    expect(startup.startupComplete).toBe(true);
    expect(startup.version).toBe('2.1.0');
  });

  it('resolves service.version dynamically from environment', () => {
    expect(resolveServiceVersion({ OTEL_SERVICE_VERSION: '1.5.2' })).toBe(
      '1.5.2',
    );
    expect(resolveServiceVersion({ APP_VERSION: '1.2.0' })).toBe('1.2.0');
    expect(resolveServiceVersion({})).toBe('1.0.0');
  });
});
