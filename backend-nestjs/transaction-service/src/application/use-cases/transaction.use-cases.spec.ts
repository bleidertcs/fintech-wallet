import { Test, TestingModule } from '@nestjs/testing';
import { TransactionUseCases } from './transaction.use-cases';
import {
  TRANSACTION_REPOSITORY_PORT,
  TransactionRepositoryPort,
} from '../../domain/ports/outbound/transaction-repository.port';
import {
  USER_SERVICE_CLIENT_PORT,
  UserServiceClientPort,
} from '../../domain/ports/outbound/user-service-client.port';
import { IdempotencyService } from '../../adapters/outbound/redis/idempotency.service';
import { KafkaProducerService } from '../../adapters/outbound/kafka/kafka-producer.service';
import { OutboxService } from '../../infrastructure/outbox/outbox.service';
import { BadRequestException } from '@nestjs/common';

describe('TransactionUseCases', () => {
  let useCases: TransactionUseCases;
  let saveTransactionMock: jest.Mock;
  let getUserMock: jest.Mock;
  let updateBalanceMock: jest.Mock;
  let isDuplicateKeyMock: jest.Mock;
  let registerKeyMock: jest.Mock;
  let sendTransferCompletedMock: jest.Mock;

  beforeEach(async () => {
    saveTransactionMock = jest.fn();
    getUserMock = jest.fn();
    updateBalanceMock = jest.fn();
    isDuplicateKeyMock = jest.fn().mockResolvedValue(false);
    registerKeyMock = jest.fn().mockResolvedValue(undefined);
    sendTransferCompletedMock = jest.fn().mockResolvedValue(undefined);

    const mockRepository: TransactionRepositoryPort = {
      saveTransaction: saveTransactionMock,
      findTransactionById: jest.fn(),
      findTransactionsByUserId: jest.fn(),
      findAllTransactions: jest.fn(),
      saveMoneyRequest: jest.fn(),
      findMoneyRequestById: jest.fn(),
      findMoneyRequestsByUserId: jest.fn(),
      updateMoneyRequestStatus: jest.fn(),
    };

    const mockUserClient: UserServiceClientPort = {
      getUser: getUserMock,
      updateBalance: updateBalanceMock,
    };

    const mockIdempotency = {
      isDuplicateKey: isDuplicateKeyMock,
      registerKey: registerKeyMock,
      computeRequestHash: jest.fn().mockReturnValue('hash-123'),
      removeKey: jest.fn().mockResolvedValue(undefined),
    } as unknown as IdempotencyService;

    const mockKafka = {
      sendTransferCompleted: sendTransferCompletedMock,
    } as unknown as KafkaProducerService;

    const module: TestingModule = await Test.createTestingModule({
      providers: [
        TransactionUseCases,
        {
          provide: TRANSACTION_REPOSITORY_PORT,
          useValue: mockRepository,
        },
        {
          provide: USER_SERVICE_CLIENT_PORT,
          useValue: mockUserClient,
        },
        {
          provide: IdempotencyService,
          useValue: mockIdempotency,
        },
        {
          provide: KafkaProducerService,
          useValue: mockKafka,
        },
        {
          provide: OutboxService,
          useValue: {
            saveEvent: jest.fn().mockResolvedValue(undefined),
            markAsPublished: jest.fn().mockResolvedValue(undefined),
          },
        },
      ],
    }).compile();

    useCases = module.get<TransactionUseCases>(TransactionUseCases);
  });

  it('debe estar definido', () => {
    expect(useCases).toBeDefined();
  });

  describe('transfer', () => {
    it('debe rechazar transferencias a uno mismo', async () => {
      await expect(
        useCases.transfer({ fromUserId: 1, toUserId: 1, amount: 100 }),
      ).rejects.toThrow(BadRequestException);
    });

    it('debe rechazar montos menores o iguales a cero', async () => {
      await expect(
        useCases.transfer({ fromUserId: 1, toUserId: 2, amount: 0 }),
      ).rejects.toThrow(BadRequestException);
    });

    it('debe rechazar si el emisor no tiene saldo suficiente', async () => {
      getUserMock.mockResolvedValueOnce({
        id: 1,
        balance: 50,
      });

      await expect(
        useCases.transfer({ fromUserId: 1, toUserId: 2, amount: 100 }),
      ).rejects.toThrow(BadRequestException);
    });

    it('debe realizar transferencia exitosa cuando las validaciones son correctas', async () => {
      getUserMock
        .mockResolvedValueOnce({ id: 1, balance: 500 }) // sender
        .mockResolvedValueOnce({ id: 2, balance: 100 }); // receiver

      updateBalanceMock.mockResolvedValue({ success: true });

      saveTransactionMock.mockResolvedValue({
        id: 101,
        fromUserId: 1,
        toUserId: 2,
        amount: 100,
        status: 'SUCCESS',
        createdAt: new Date(),
      });

      const result = await useCases.transfer({
        fromUserId: 1,
        toUserId: 2,
        amount: 100,
        idempotencyKey: 'test-key-123',
      });

      expect(result.id).toBe(101);
      expect(updateBalanceMock).toHaveBeenCalledWith(1, -100);
      expect(updateBalanceMock).toHaveBeenCalledWith(2, 100);
      expect(sendTransferCompletedMock).toHaveBeenCalledWith({
        fromUser: 1,
        toUser: 2,
        amount: 100,
      });
      expect(registerKeyMock).toHaveBeenCalledWith(
        'test-key-123',
        BigInt(1),
        24,
        'hash-123',
        expect.objectContaining({
          id: 101,
          fromUserId: 1,
          toUserId: 2,
          amount: 100,
          status: 'SUCCESS',
        }),
      );
    });
  });
});
