import { Module } from '@nestjs/common';
import { ConfigModule } from '@nestjs/config';
import { PrismaModule } from '../persistence/prisma.module';
import { IdempotencyService } from './idempotency.service';
import { QrIntentService } from './qr-intent.service';

@Module({
  imports: [ConfigModule, PrismaModule],
  providers: [IdempotencyService, QrIntentService],
  exports: [IdempotencyService, QrIntentService],
})
export class RedisModule {}
