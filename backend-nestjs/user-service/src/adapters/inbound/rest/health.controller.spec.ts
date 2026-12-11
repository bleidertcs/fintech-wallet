import { Test, TestingModule } from '@nestjs/testing';
import { HealthController } from './health.controller';
import { PrismaService } from '../../outbound/persistence/prisma.service';

describe('HealthController (user-service)', () => {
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

  it('includes dynamic service version in liveness and startup probes', () => {
    process.env.OTEL_SERVICE_VERSION = '2.1.0';
    const live = controller.getLiveness();
    const startup = controller.getStartup();
    delete process.env.OTEL_SERVICE_VERSION;
    expect(live.version).toBe('2.1.0');
    expect(startup.version).toBe('2.1.0');
  });
});
