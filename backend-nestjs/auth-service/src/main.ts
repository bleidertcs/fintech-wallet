import {
  startTelemetry,
  createWinstonLogger,
} from './infrastructure/telemetry';

// Inicializar telemetría ANTES de cargar cualquier otro módulo para auto-instrumentar HTTP/Prisma
startTelemetry();

import { NestFactory } from '@nestjs/core';
import { ValidationPipe, Logger } from '@nestjs/common';
import { DocumentBuilder, SwaggerModule } from '@nestjs/swagger';
import helmet from 'helmet';
import { AppModule } from './app.module';

async function bootstrap() {
  const app = await NestFactory.create(AppModule, {
    logger: createWinstonLogger(),
  });

  const logger = new Logger('Bootstrap');

  const allowedOrigins = (
    process.env.CORS_ORIGINS ||
    'http://localhost,http://localhost:5173,http://localhost:8080'
  )
    .split(',')
    .map((origin) => origin.trim())
    .filter(Boolean);

  app.use(helmet());
  app.enableCors({
    origin: allowedOrigins,
    credentials: true,
    methods: ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'OPTIONS'],
    allowedHeaders: ['Content-Type', 'Authorization', 'X-Correlation-Id'],
  });
  app.useGlobalPipes(
    new ValidationPipe({
      whitelist: true,
      transform: true,
      forbidNonWhitelisted: true,
    }),
  );

  const config = new DocumentBuilder()
    .setTitle('Auth Service API')
    .setDescription(
      'Servicio de Autenticación y 2FA de FinTech Wallet (NestJS)',
    )
    .setVersion('1.0')
    .addBearerAuth()
    .build();

  const document = SwaggerModule.createDocument(app, config);
  SwaggerModule.setup('auth/docs', app, document);
  SwaggerModule.setup('api-docs', app, document);

  const port = process.env.PORT || 3001;
  await app.listen(port);
  logger.log(`Auth Service iniciado exitosamente en puerto ${port}`);
  logger.log(
    `Documentación Swagger disponible en http://localhost/auth/docs o http://localhost:${port}/auth/docs`,
  );
}
void bootstrap();
