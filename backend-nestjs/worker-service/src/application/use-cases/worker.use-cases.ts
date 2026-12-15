import { Inject, Injectable, Logger, NotFoundException } from '@nestjs/common';
import { WorkerServicePort } from '../../domain/ports/worker-service.port';
import {
  WORKER_REPOSITORY_PORT,
  WorkerRepositoryPort,
} from '../../domain/ports/worker-repository.port';
import {
  PDF_GENERATOR_PORT,
  PdfGeneratorPort,
  TransactionReceiptData,
} from '../../domain/ports/pdf-generator.port';
import { StatementJobEntity } from '../../domain/entities/statement-job.entity';
import { AuditLogEntity } from '../../domain/entities/audit-log.entity';

@Injectable()
export class WorkerUseCases implements WorkerServicePort {
  private readonly logger = new Logger(WorkerUseCases.name);

  constructor(
    @Inject(WORKER_REPOSITORY_PORT)
    private readonly repository: WorkerRepositoryPort,
    @Inject(PDF_GENERATOR_PORT)
    private readonly pdfGenerator: PdfGeneratorPort,
  ) {}

  async requestStatement(userId: number): Promise<StatementJobEntity> {
    this.logger.log(
      `Creando trabajo de extracto bancario para userId: ${userId}`,
    );
    const job = await this.repository.createJob(userId);

    // Generar PDF asincrónicamente
    this.processPdfGeneration(job.id, userId).catch((err: unknown) => {
      const msg = err instanceof Error ? err.message : 'Unknown error';
      const stack = err instanceof Error ? err.stack : undefined;
      this.logger.error(
        `Error procesando PDF para jobId ${job.id}: ${msg}`,
        stack,
      );
    });

    return job;
  }

  private async processPdfGeneration(
    jobId: number,
    userId: number,
  ): Promise<void> {
    try {
      await this.repository.updateJobStatus(jobId, 'IN_PROGRESS');
      const pdfPath = await this.pdfGenerator.generateStatementPdf(
        jobId,
        userId,
      );
      await this.repository.updateJobStatus(jobId, 'COMPLETED', pdfPath);
      this.logger.log(
        `PDF generado exitosamente para jobId ${jobId} en ${pdfPath}`,
      );
    } catch (error: unknown) {
      const msg =
        error instanceof Error ? error.message : 'Error al generar PDF';
      await this.repository.updateJobStatus(jobId, 'FAILED', undefined, msg);
      throw error;
    }
  }

  async getJob(jobId: number): Promise<StatementJobEntity> {
    const job = await this.repository.findJobById(jobId);
    if (!job) {
      throw new NotFoundException(
        `Trabajo de extracto id ${jobId} no encontrado`,
      );
    }
    return job;
  }

  async getJobsByUser(userId: number): Promise<StatementJobEntity[]> {
    return this.repository.findJobsByUserId(userId);
  }

  async getAuditLogsForUser(userId: number): Promise<AuditLogEntity[]> {
    return this.repository.findAuditLogsByUserId(userId);
  }

  async recordTransactionAudit(
    fromUserId: number | null,
    toUserId: number | null,
    amount: number,
    eventType: string,
    details: string,
  ): Promise<AuditLogEntity> {
    this.logger.log(`Registrando auditoría: ${eventType} - ${amount} USD`);
    return this.repository.createAuditLog({
      fromUserId: fromUserId ?? undefined,
      toUserId: toUserId ?? undefined,
      amount,
      eventType,
      details,
      timestamp: new Date(),
    });
  }

  async generateTransactionReceipt(
    transactionId: number,
    hints?: Partial<TransactionReceiptData>,
  ): Promise<Buffer> {
    let txData: Partial<TransactionReceiptData> = {
      transactionId,
      ...hints,
    };

    const txBaseUrl =
      process.env.TRANSACTION_SERVICE_URL || 'http://transaction-service:8083';
    try {
      const controller = new AbortController();
      const timeout = setTimeout(() => controller.abort(), 2500);
      const res = await fetch(`${txBaseUrl}/transactions/${transactionId}`, {
        signal: controller.signal,
      });
      clearTimeout(timeout);
      if (res.ok) {
        const remote = (await res.json()) as {
          id?: number;
          fromUserId?: number;
          toUserId?: number;
          amount?: number;
          status?: string;
          createdAt?: string;
        };
        txData = {
          transactionId: remote.id ?? transactionId,
          fromUserId: remote.fromUserId ?? hints?.fromUserId,
          toUserId: remote.toUserId ?? hints?.toUserId,
          fromName: hints?.fromName,
          toName: hints?.toName,
          amount: Number(remote.amount ?? hints?.amount ?? 0),
          currency: hints?.currency ?? 'VES',
          status: remote.status ?? hints?.status ?? 'SUCCESS',
          createdAt: remote.createdAt ?? hints?.createdAt ?? new Date(),
        };
      }
    } catch {
      // Fallback to hints if transaction-service is unreachable or in offline tests
    }

    if (txData.amount === undefined || Number.isNaN(txData.amount)) {
      throw new NotFoundException(
        `Transacción #${transactionId} no encontrada para generar comprobante`,
      );
    }

    return this.pdfGenerator.generateTransactionReceiptPdf({
      transactionId: txData.transactionId ?? transactionId,
      fromUserId: txData.fromUserId,
      toUserId: txData.toUserId,
      fromName: txData.fromName,
      toName: txData.toName,
      amount: txData.amount,
      currency: txData.currency ?? 'VES',
      status: txData.status ?? 'SUCCESS',
      createdAt: txData.createdAt ?? new Date(),
    });
  }
}
