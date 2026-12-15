import {
  Injectable,
  Logger,
  OnModuleDestroy,
  OnModuleInit,
} from '@nestjs/common';
import { Kafka, Producer } from 'kafkajs';
import { randomUUID } from 'crypto';
import {
  SecurityAlertEvent,
  SecurityAlertPort,
} from '../../../domain/ports/outbound/security-alert.port';

@Injectable()
export class KafkaSecurityAlertAdapter
  implements SecurityAlertPort, OnModuleInit, OnModuleDestroy
{
  private readonly logger = new Logger(KafkaSecurityAlertAdapter.name);
  private readonly producer: Producer;
  private isConnected = false;

  constructor() {
    const brokers = (process.env.KAFKA_BROKERS || 'kafka:29092').split(',');
    const kafka = new Kafka({
      clientId: 'auth-service-security-producer',
      brokers,
      retry: {
        initialRetryTime: 300,
        retries: 3,
      },
    });
    this.producer = kafka.producer();
  }

  async onModuleInit(): Promise<void> {
    try {
      await this.producer.connect();
      this.isConnected = true;
    } catch (error: unknown) {
      const msg = error instanceof Error ? error.message : 'Unknown error';
      this.logger.warn(
        `Kafka SecurityAlert producer diferido en arranque: ${msg}`,
      );
    }
  }

  async onModuleDestroy(): Promise<void> {
    if (!this.isConnected) return;
    try {
      await this.producer.disconnect();
      this.isConnected = false;
    } catch (error: unknown) {
      const msg = error instanceof Error ? error.message : 'Unknown error';
      this.logger.warn(`Error desconectando Kafka SecurityAlert: ${msg}`);
    }
  }

  async publishSecurityAlert(event: SecurityAlertEvent): Promise<void> {
    const topic =
      process.env.KAFKA_TOPIC_AUTH_SECURITY_ALERT || 'auth_security_alert';
    try {
      if (!this.isConnected) {
        await this.producer.connect();
        this.isConnected = true;
      }

      const envelope = {
        eventId: randomUUID(),
        eventType: event.type,
        version: 1,
        occurredAt: event.occurredAt,
        producer: 'auth-service',
        data: event,
      };

      await this.producer.send({
        topic,
        messages: [
          {
            key: event.email,
            value: JSON.stringify(envelope),
          },
        ],
      });
    } catch (error: unknown) {
      this.isConnected = false;
      const msg = error instanceof Error ? error.message : 'Unknown error';
      this.logger.warn(
        `No se pudo publicar alerta de seguridad (${event.type}) en Kafka: ${msg}`,
      );
    }
  }
}
