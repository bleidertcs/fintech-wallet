import { Test, TestingModule } from '@nestjs/testing';
import { CommandBus, QueryBus } from '@nestjs/cqrs';
import { TransactionController } from './transaction.controller';
import {
  TRANSACTION_SERVICE_PORT,
  TransactionServicePort,
} from '../../../domain/ports/inbound/transaction-service.port';
import { TransferMoneyCommand } from '../../../application/commands/transfer-money.command';
import { QrIntentService } from '../../outbound/redis/qr-intent.service';

describe('TransactionController', () => {
  let controller: TransactionController;
  let mockService: jest.Mocked<TransactionServicePort>;
  let mockCommandBus: { execute: jest.Mock };
  let mockQueryBus: { execute: jest.Mock };
  let mockQrIntentService: { createIntent: jest.Mock; getIntent: jest.Mock };

  beforeEach(async () => {
    mockService = {
      transfer: jest.fn(),
      getTransactionById: jest.fn(),
      getUserTransactions: jest.fn(),
      getAllTransactions: jest.fn(),
      createMoneyRequest: jest.fn(),
      getUserMoneyRequests: jest.fn(),
      acceptMoneyRequest: jest.fn(),
      rejectMoneyRequest: jest.fn(),
    };
    mockCommandBus = { execute: jest.fn() };
    mockQueryBus = { execute: jest.fn() };
    mockQrIntentService = {
      createIntent: jest.fn(),
      getIntent: jest.fn(),
    };

    const module: TestingModule = await Test.createTestingModule({
      controllers: [TransactionController],
      providers: [
        { provide: CommandBus, useValue: mockCommandBus },
        { provide: QueryBus, useValue: mockQueryBus },
        { provide: TRANSACTION_SERVICE_PORT, useValue: mockService },
        { provide: QrIntentService, useValue: mockQrIntentService },
      ],
    }).compile();

    controller = module.get<TransactionController>(TransactionController);
  });

  it('debe estar definido', () => {
    expect(controller).toBeDefined();
  });

  it('debe delegar la transferencia al CommandBus CQRS y retornar la respuesta formateada', async () => {
    mockCommandBus.execute.mockResolvedValue({
      id: 1,
      fromUserId: 10,
      toUserId: 20,
      amount: 250,
      status: 'SUCCESS',
      createdAt: new Date(),
    });

    const response = await controller.transfer(
      { fromUserId: 10, toUserId: 20, amount: 250 },
      'idem-key-1',
    );

    expect(response.id).toBe(1);
    expect(mockCommandBus.execute).toHaveBeenCalledWith(
      expect.any(TransferMoneyCommand),
    );
  });

  it('debe generar un intento QR dinámico de un solo uso', async () => {
    mockQrIntentService.createIntent.mockResolvedValue({
      intentId: 'qr-uuid-1',
      recipientId: 2,
      amount: 50,
      currency: 'VES',
      singleUse: true,
      createdAt: '2026-12-15T00:00:00.000Z',
      expiresAt: '2026-12-15T00:05:00.000Z',
    });

    const result = await controller.createQrIntent({
      recipientId: 2,
      amount: 50,
    });
    expect(result.intentId).toBe('qr-uuid-1');
    expect(result.singleUse).toBe(true);
  });
});
