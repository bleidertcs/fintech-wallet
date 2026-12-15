import { BadRequestException } from '@nestjs/common';
import { ConfigService } from '@nestjs/config';
import { QrIntentService } from './qr-intent.service';

describe('QrIntentService', () => {
  it('crea un intento QR de un solo uso y rechaza una segunda redención', async () => {
    const config = {
      get: jest.fn((_: string, def: unknown) => def),
    } as unknown as ConfigService;

    const service = new QrIntentService(config);
    const intent = await service.createIntent({
      recipientId: 10,
      amount: 120,
      currency: 'VES',
      description: 'Pago prueba',
      ttlSeconds: 300,
    });

    expect(intent.intentId).toBeDefined();
    expect(intent.singleUse).toBe(true);

    const active = await service.getIntent(intent.intentId);
    expect(active.amount).toBe(120);

    const consumed = await service.consumeIntent(intent.intentId);
    expect(consumed.recipientId).toBe(10);

    await expect(service.consumeIntent(intent.intentId)).rejects.toThrow(
      BadRequestException,
    );
  });
});
