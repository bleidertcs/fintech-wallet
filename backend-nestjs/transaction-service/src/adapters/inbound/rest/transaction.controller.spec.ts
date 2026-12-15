import { Test, TestingModule } from '@nestjs/testing';
import { CommandBus, QueryBus } from '@nestjs/cqrs';
import { TransactionController } from './transaction.controller';
import {
  TRANSACTION_SERVICE_PORT,
  TransactionServicePort,
} from '../../../domain/ports/inbound/transaction-service.port';
import { TransferMoneyCommand } from '../../../application/commands/transfer-money.command';

describe('TransactionController', () => {
  let controller: TransactionController;
  let mockService: jest.Mocked<TransactionServicePort>;
  let mockCommandBus: { execute: jest.Mock };
  let mockQueryBus: { execute: jest.Mock };

  beforeEach(async () => {
    mockService = {
      transfer: jest.fn(),
      getUserTransactions: jest.fn(),
      getAllTransactions: jest.fn(),
      createMoneyRequest: jest.fn(),
      getUserMoneyRequests: jest.fn(),
      acceptMoneyRequest: jest.fn(),
      rejectMoneyRequest: jest.fn(),
    };
    mockCommandBus = { execute: jest.fn() };
    mockQueryBus = { execute: jest.fn() };

    const module: TestingModule = await Test.createTestingModule({
      controllers: [TransactionController],
      providers: [
        { provide: CommandBus, useValue: mockCommandBus },
        { provide: QueryBus, useValue: mockQueryBus },
        { provide: TRANSACTION_SERVICE_PORT, useValue: mockService },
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
});
