import {
  Injectable,
  OnModuleInit,
  OnModuleDestroy,
  Logger,
} from '@nestjs/common';
import { OutboxService } from './outbox.service';

@Injectable()
export class OutboxPublisherService implements OnModuleInit, OnModuleDestroy {
  private readonly logger = new Logger(OutboxPublisherService.name);
  private timer: NodeJS.Timeout | null = null;

  constructor(private readonly outboxService: OutboxService) {}

  onModuleInit() {
    this.timer = setInterval(() => {
      void this.outboxService
        .processPendingEvents()
        .then((count) => {
          if (count > 0) {
            this.logger.log(
              `Publicados ${count} eventos pendientes del Outbox a Kafka.`,
            );
          }
        })
        .catch((error: unknown) => {
          const message =
            error instanceof Error ? error.message : 'Unknown error';
          this.logger.error(`Error en poller de Outbox: ${message}`);
        });
    }, 3000);
  }

  onModuleDestroy() {
    if (this.timer) {
      clearInterval(this.timer);
    }
  }
}
