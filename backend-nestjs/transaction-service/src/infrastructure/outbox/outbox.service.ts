import { Injectable, Logger } from '@nestjs/common';
import { Prisma } from '@prisma/client';
import { PrismaService } from '../../adapters/outbound/persistence/prisma.service';
import { KafkaProducerService } from '../../adapters/outbound/kafka/kafka-producer.service';

interface TransferOutboxPayload {
  fromUser: number;
  toUser: number;
  amount: number;
}

interface OutboxRow {
  id: string;
  aggregateType: string;
  aggregateId: string;
  eventType: string;
  payload: unknown;
  status: string;
  createdAt: Date;
}

@Injectable()
export class OutboxService {
  private readonly logger = new Logger(OutboxService.name);

  constructor(
    private readonly prisma: PrismaService,
    private readonly kafkaProducer: KafkaProducerService,
  ) {}

  async createOutboxEvent(
    aggregateType: string,
    aggregateId: string,
    eventType: string,
    payload: Prisma.InputJsonValue,
  ): Promise<void> {
    await this.prisma.outboxEvent.create({
      data: {
        aggregateType,
        aggregateId,
        eventType,
        payload,
        status: 'PENDING',
      },
    });
  }

  async processPendingEvents(): Promise<number> {
    return this.prisma.$transaction(async (tx) => {
      const pendingEvents = await tx.$queryRaw<OutboxRow[]>`
        SELECT
          id,
          aggregate_type AS "aggregateType",
          aggregate_id AS "aggregateId",
          event_type AS "eventType",
          payload,
          status,
          created_at AS "createdAt"
        FROM outbox_events
        WHERE status IN ('PENDING', 'FAILED')
        ORDER BY created_at ASC
        LIMIT 20
        FOR UPDATE SKIP LOCKED
      `;

      let processedCount = 0;

      for (const event of pendingEvents) {
        try {
          if (event.eventType === 'TRANSFER_COMPLETED') {
            const payload = event.payload as TransferOutboxPayload;
            await this.kafkaProducer.sendTransferCompleted({
              fromUser: Number(payload.fromUser),
              toUser: Number(payload.toUser),
              amount: Number(payload.amount),
            });
          }

          await tx.outboxEvent.update({
            where: { id: event.id },
            data: {
              status: 'PUBLISHED',
              processedAt: new Date(),
            },
          });
          processedCount++;
        } catch (err: unknown) {
          const message = err instanceof Error ? err.message : 'Unknown error';
          this.logger.warn(
            `Error temporal procesando outbox event ${event.id}: ${message}. Se reintentará en el próximo ciclo.`,
          );
          await tx.outboxEvent.update({
            where: { id: event.id },
            data: { status: 'FAILED' },
          });
        }
      }

      return processedCount;
    });
  }
}
