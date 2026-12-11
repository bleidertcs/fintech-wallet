import { HealthController } from './health.controller';

describe('HealthController', () => {
  let controller: HealthController;

  beforeEach(() => {
    controller = new HealthController();
  });

  it('debe retornar estado OK con version dinamica', () => {
    process.env.OTEL_SERVICE_VERSION = '2.1.0';
    const result = controller.checkHealth();
    delete process.env.OTEL_SERVICE_VERSION;
    expect(result.status).toBe('OK');
    expect(result.service).toBe('notification-service');
    expect(result.version).toBe('2.1.0');
    expect(result.timestamp).toBeDefined();
  });
});
