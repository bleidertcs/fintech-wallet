import { Test, TestingModule } from '@nestjs/testing';
import { HealthController } from './health.controller';
import { PrismaService } from '../../outbound/persistence/prisma.service';
import { resolveServiceVersion } from '../../../infrastructure/telemetry/tracing';

describe('HealthController & Telemetry Version (auth-service)', () => {
  let controller: HealthController;

  beforeEach(async () => {
    const module: TestingModule = await Test.createTestingModule({
      controllers: [HealthController],
      providers: [
        {
          provide: PrismaService,
          useValue: { $queryRaw: jest.fn().mockResolvedValue([1]) },
        },
      ],
    }).compile();

    controller = module.get<HealthController>(HealthController);
  });

  it('exposes root GET /health delegating to liveness check', () => {
    const res = controller.check();
    expect(res.status).toBe('ok');
    expect(res.service).toBe('auth-service');
  });

  it('resolves service.version dynamically from OTEL_SERVICE_VERSION, APP_VERSION, or default 1.0.0', () => {
    expect(resolveServiceVersion({ OTEL_SERVICE_VERSION: '2.3.1', APP_VERSION: '1.9.0' })).toBe('2.3.1');
    expect(resolveServiceVersion({ APP_VERSION: '1.4.0' })).toBe('1.4.0');
    expect(resolveServiceVersion({})).toBe('1.0.0');
  });
});
