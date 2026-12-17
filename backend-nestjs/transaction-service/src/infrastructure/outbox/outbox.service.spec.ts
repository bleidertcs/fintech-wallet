import { OutboxService } from './outbox.service';
import { PrismaService } from '../../adapters/outbound/persistence/prisma.service';
import { KafkaProducerService } from '../../adapters/outbound/kafka/kafka-producer.service';

describe('OutboxService (Multi-Replica SKIP LOCKED)', () => {
  it('usa $transaction y SELECT ... FOR UPDATE SKIP LOCKED al procesar eventos pendientes', async () => {
    const queryRawMock = jest.fn<Promise<unknown[]>, [TemplateStringsArray]>(
      () =>
        Promise.resolve([
          {
            id: 'evt-1',
            aggregateType: 'Transaction',
            aggregateId: '101',
            eventType: 'TRANSFER_COMPLETED',
            payload: { fromUser: 1, toUser: 2, amount: 75 },
            status: 'PENDING',
            createdAt: new Date(),
          },
        ]),
    );
    const updateMock = jest.fn<
      Promise<unknown>,
      [{ where: { id: string }; data: { status: string; processedAt?: Date } }]
    >(() => Promise.resolve({}));

    const txClient = {
      $queryRaw: queryRawMock,
      outboxEvent: { update: updateMock },
    };

    const prismaMock = {
      $transaction: jest
        .fn()
        .mockImplementation((cb: (tx: typeof txClient) => Promise<number>) =>
          cb(txClient),
        ),
      outboxEvent: { create: jest.fn() },
    } as unknown as PrismaService;

    const kafkaMock = {
      sendTransferCompleted: jest.fn().mockResolvedValue(undefined),
    } as unknown as KafkaProducerService;

    const service = new OutboxService(prismaMock, kafkaMock);
    const count = await service.processPendingEvents();

    expect(count).toBe(1);
    expect(queryRawMock).toHaveBeenCalledTimes(1);
    const sqlStrings = queryRawMock.mock.calls[0]?.[0];
    expect(sqlStrings?.join(' ')).toContain('FOR UPDATE SKIP LOCKED');
    expect(updateMock).toHaveBeenCalledTimes(1);
    const updateArg = updateMock.mock.calls[0]?.[0];
    expect(updateArg?.where.id).toBe('evt-1');
    expect(updateArg?.data.status).toBe('PUBLISHED');
    expect(updateArg?.data.processedAt).toBeInstanceOf(Date);
  });

  it('marca el evento como FAILED si falla el envío a Kafka sin abortar el lote', async () => {
    const queryRawMock = jest.fn().mockResolvedValue([
      {
        id: 'evt-fail',
        aggregateType: 'Transaction',
        aggregateId: '102',
        eventType: 'TRANSFER_COMPLETED',
        payload: { fromUser: 1, toUser: 2, amount: 50 },
        status: 'PENDING',
        createdAt: new Date(),
      },
    ]);
    const updateMock = jest.fn().mockResolvedValue({});
    const txClient = {
      $queryRaw: queryRawMock,
      outboxEvent: { update: updateMock },
    };

    const prismaMock = {
      $transaction: jest
        .fn()
        .mockImplementation((cb: (tx: typeof txClient) => Promise<number>) =>
          cb(txClient),
        ),
    } as unknown as PrismaService;

    const kafkaMock = {
      sendTransferCompleted: jest
        .fn()
        .mockRejectedValue(new Error('Kafka down')),
    } as unknown as KafkaProducerService;

    const service = new OutboxService(prismaMock, kafkaMock);
    const count = await service.processPendingEvents();

    expect(count).toBe(0);
    expect(updateMock).toHaveBeenCalledWith({
      where: { id: 'evt-fail' },
      data: { status: 'FAILED' },
    });
  });
});
