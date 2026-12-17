import {
  Controller,
  Get,
  Post,
  Put,
  Body,
  Param,
  Headers,
  Inject,
  Optional,
  ParseIntPipe,
  HttpCode,
  HttpStatus,
} from '@nestjs/common';
import { CommandBus, QueryBus } from '@nestjs/cqrs';
import {
  ApiTags,
  ApiOperation,
  ApiResponse,
  ApiHeader,
  ApiParam,
} from '@nestjs/swagger';
import {
  TRANSACTION_SERVICE_PORT,
  TransactionServicePort,
} from '../../../domain/ports/inbound/transaction-service.port';
import { TransferRequestDto } from './dto/transfer-request.dto';
import { TransferResponseDto } from './dto/transfer-response.dto';
import { MoneyRequestDto } from './dto/money-request.dto';
import { CreateQrIntentDto, QrIntentResponseDto } from './dto/qr-intent.dto';
import { TransferMoneyCommand } from '../../../application/commands/transfer-money.command';
import { GetTransactionHistoryQuery } from '../../../application/queries/get-transaction-history.query';
import { QrIntentService } from '../../outbound/redis/qr-intent.service';

@ApiTags('Transactions')
@Controller('transactions')
export class TransactionController {
  constructor(
    private readonly commandBus: CommandBus,
    private readonly queryBus: QueryBus,
    @Inject(TRANSACTION_SERVICE_PORT)
    private readonly transactionService: TransactionServicePort,
    @Optional() private readonly qrIntentService?: QrIntentService,
  ) {}

  @Get('health')
  @ApiOperation({ summary: 'Healthcheck para Ingress' })
  getHealth() {
    return {
      status: 'OK',
      service: 'transaction-service',
      timestamp: new Date().toISOString(),
    };
  }

  @Post('transfer')
  @HttpCode(HttpStatus.OK)
  @ApiOperation({
    summary: 'Realizar transferencia entre usuarios (Idempotente + CQRS)',
  })
  @ApiHeader({
    name: 'X-Idempotency-Key',
    required: false,
    description:
      'Clave única para garantizar la idempotencia de la transferencia',
  })
  @ApiResponse({
    status: 200,
    type: TransferResponseDto,
    description: 'Transferencia realizada con éxito',
  })
  @ApiResponse({
    status: 400,
    description: 'Saldo insuficiente o datos inválidos',
  })
  async transfer(
    @Body() dto: TransferRequestDto,
    @Headers('x-idempotency-key') idempotencyKey?: string,
  ): Promise<TransferResponseDto> {
    const finalIdempotencyKey = idempotencyKey || dto.idempotencyKey;
    const result = await this.commandBus.execute<
      TransferMoneyCommand,
      TransferResponseDto
    >(
      new TransferMoneyCommand(
        dto.fromUserId,
        dto.toUserId,
        dto.amount,
        finalIdempotencyKey,
        dto.qrIntentId,
      ),
    );

    return {
      id: result.id,
      fromUserId: result.fromUserId,
      toUserId: result.toUserId,
      amount: result.amount,
      status: result.status,
      createdAt: result.createdAt,
    };
  }

  @Post('qr-intent')
  @ApiOperation({
    summary: 'Generar intento de pago QR dinámico de un solo uso',
  })
  @ApiResponse({ status: 201, type: QrIntentResponseDto })
  async createQrIntent(
    @Body() dto: CreateQrIntentDto,
  ): Promise<QrIntentResponseDto> {
    if (!this.qrIntentService) {
      throw new Error('QrIntentService no disponible');
    }
    return this.qrIntentService.createIntent({
      recipientId: dto.recipientId,
      amount: dto.amount,
      currency: dto.currency,
      description: dto.description,
      ttlSeconds: dto.ttlSeconds,
    });
  }

  @Get('qr-intent/:intentId')
  @ApiOperation({
    summary: 'Consultar un intento de pago QR dinámico activo',
  })
  @ApiParam({ name: 'intentId', description: 'ID del intento QR' })
  @ApiResponse({ status: 200, type: QrIntentResponseDto })
  async getQrIntent(
    @Param('intentId') intentId: string,
  ): Promise<QrIntentResponseDto> {
    if (!this.qrIntentService) {
      throw new Error('QrIntentService no disponible');
    }
    return this.qrIntentService.getIntent(intentId);
  }

  @Get('user/:userId')
  @ApiOperation({
    summary: 'Obtener historial de transacciones por usuario (CQRS Query)',
  })
  @ApiParam({ name: 'userId', description: 'ID del usuario' })
  @ApiResponse({ status: 200, type: [TransferResponseDto] })
  async getByUser(
    @Param('userId', ParseIntPipe) userId: number,
  ): Promise<TransferResponseDto[]> {
    return this.queryBus.execute(new GetTransactionHistoryQuery(userId));
  }

  @Get('all')
  @ApiOperation({ summary: 'Listar todas las transacciones (Administración)' })
  @ApiResponse({ status: 200, type: [TransferResponseDto] })
  async getAll(): Promise<TransferResponseDto[]> {
    const list = await this.transactionService.getAllTransactions();
    return list.map((t) => ({
      id: t.id,
      fromUserId: t.fromUserId,
      toUserId: t.toUserId,
      amount: t.amount,
      status: t.status,
      createdAt: t.createdAt,
    }));
  }

  @Post('request')
  @ApiOperation({ summary: 'Crear solicitud de dinero a otro usuario' })
  @ApiResponse({ status: 201, type: MoneyRequestDto })
  async createRequest(@Body() dto: MoneyRequestDto): Promise<MoneyRequestDto> {
    const result = await this.transactionService.createMoneyRequest({
      requesterId: dto.requesterId,
      targetId: dto.targetId,
      amount: dto.amount,
      message: dto.message,
    });

    return {
      id: result.id,
      requesterId: result.requesterId,
      targetId: result.targetId,
      amount: result.amount,
      message: result.message,
      status: result.status,
      createdAt: result.createdAt,
    };
  }

  @Get('requests/:userId')
  @ApiOperation({
    summary: 'Obtener solicitudes de dinero vinculadas a un usuario',
  })
  @ApiParam({ name: 'userId', description: 'ID del usuario' })
  @ApiResponse({ status: 200, type: [MoneyRequestDto] })
  async getRequests(
    @Param('userId', ParseIntPipe) userId: number,
  ): Promise<MoneyRequestDto[]> {
    const list = await this.transactionService.getUserMoneyRequests(userId);
    return list.map((r) => ({
      id: r.id,
      requesterId: r.requesterId,
      targetId: r.targetId,
      amount: r.amount,
      message: r.message,
      status: r.status,
      createdAt: r.createdAt,
    }));
  }

  @Put('requests/:id/accept')
  @ApiOperation({
    summary: 'Aceptar solicitud de dinero (Ejecuta transferencia implícita)',
  })
  @ApiParam({ name: 'id', description: 'ID de la solicitud' })
  @ApiResponse({ status: 200, type: TransferResponseDto })
  async acceptRequest(
    @Param('id', ParseIntPipe) id: number,
  ): Promise<TransferResponseDto> {
    const result = await this.transactionService.acceptMoneyRequest(id, 0);
    return {
      id: result.id,
      fromUserId: result.fromUserId,
      toUserId: result.toUserId,
      amount: result.amount,
      status: result.status,
      createdAt: result.createdAt,
    };
  }

  @Put('requests/:id/reject')
  @ApiOperation({ summary: 'Rechazar solicitud de dinero' })
  @ApiParam({ name: 'id', description: 'ID de la solicitud' })
  @ApiResponse({ status: 200, type: MoneyRequestDto })
  async rejectRequest(
    @Param('id', ParseIntPipe) id: number,
  ): Promise<MoneyRequestDto> {
    const result = await this.transactionService.rejectMoneyRequest(id, 0);
    return {
      id: result.id,
      requesterId: result.requesterId,
      targetId: result.targetId,
      amount: result.amount,
      message: result.message,
      status: result.status,
      createdAt: result.createdAt,
    };
  }

  @Get(':id')
  @ApiOperation({ summary: 'Obtener una transacción por su ID' })
  @ApiParam({ name: 'id', description: 'ID de la transacción' })
  @ApiResponse({ status: 200, type: TransferResponseDto })
  async getById(
    @Param('id', ParseIntPipe) id: number,
  ): Promise<TransferResponseDto> {
    const result = await this.transactionService.getTransactionById(id);
    return {
      id: result.id,
      fromUserId: result.fromUserId,
      toUserId: result.toUserId,
      amount: result.amount,
      status: result.status,
      createdAt: result.createdAt,
    };
  }
}
