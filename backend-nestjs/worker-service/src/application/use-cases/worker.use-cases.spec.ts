import { Test, TestingModule } from '@nestjs/testing';
import { WorkerUseCases } from './worker.use-cases';
import {
  WORKER_REPOSITORY_PORT,
  WorkerRepositoryPort,
} from '../../domain/ports/worker-repository.port';
import {
  PDF_GENERATOR_PORT,
  PdfGeneratorPort,
} from '../../domain/ports/pdf-generator.port';
import { StatementJobEntity } from '../../domain/entities/statement-job.entity';
import { AuditLogEntity } from '../../domain/entities/audit-log.entity';
import { NotFoundException } from '@nestjs/common';

describe('WorkerUseCases', () => {
  let useCases: WorkerUseCases;
  let createJobMock: jest.Mock;
  let findJobByIdMock: jest.Mock;
  let updateJobStatusMock: jest.Mock;
  let createAuditLogMock: jest.Mock;
  let generateStatementPdfMock: jest.Mock;
  let generateTransactionReceiptPdfMock: jest.Mock;

  beforeEach(async () => {
    createJobMock = jest.fn();
    findJobByIdMock = jest.fn();
    updateJobStatusMock = jest.fn();
    createAuditLogMock = jest.fn();
    generateStatementPdfMock = jest.fn();
    generateTransactionReceiptPdfMock = jest
      .fn()
      .mockResolvedValue(Buffer.from('%PDF-1.4 receipt'));

    const mockRepository: Partial<jest.Mocked<WorkerRepositoryPort>> = {
      createJob: createJobMock,
      findJobById: findJobByIdMock,
      findJobsByUserId: jest.fn(),
      updateJobStatus: updateJobStatusMock,
      createAuditLog: createAuditLogMock,
      findAuditLogsByUserId: jest.fn(),
    };

    const mockPdfGenerator: Partial<jest.Mocked<PdfGeneratorPort>> = {
      generateStatementPdf: generateStatementPdfMock,
      generateTransactionReceiptPdf: generateTransactionReceiptPdfMock,
    };

    const module: TestingModule = await Test.createTestingModule({
      providers: [
        WorkerUseCases,
        {
          provide: WORKER_REPOSITORY_PORT,
          useValue: mockRepository,
        },
        {
          provide: PDF_GENERATOR_PORT,
          useValue: mockPdfGenerator,
        },
      ],
    }).compile();

    useCases = module.get<WorkerUseCases>(WorkerUseCases);
  });

  it('should be defined', () => {
    expect(useCases).toBeDefined();
  });

  describe('requestStatement', () => {
    it('should create a statement job and process PDF generation', async () => {
      const mockJob = new StatementJobEntity({
        id: 1,
        userId: 10,
        status: 'PENDING',
        createdAt: new Date(),
      });

      createJobMock.mockResolvedValue(mockJob);
      updateJobStatusMock.mockResolvedValue(mockJob);
      generateStatementPdfMock.mockResolvedValue(
        '/tmp/statements/statement_job_1.pdf',
      );

      const result = await useCases.requestStatement(10);

      expect(result).toEqual(mockJob);
      expect(createJobMock).toHaveBeenCalledWith(10);
    });
  });

  describe('getJob', () => {
    it('should return a statement job if found', async () => {
      const mockJob = new StatementJobEntity({
        id: 1,
        userId: 10,
        status: 'COMPLETED',
      });
      findJobByIdMock.mockResolvedValue(mockJob);

      const result = await useCases.getJob(1);
      expect(result).toEqual(mockJob);
    });

    it('should throw NotFoundException if job is not found', async () => {
      findJobByIdMock.mockResolvedValue(null);

      await expect(useCases.getJob(999)).rejects.toThrow(NotFoundException);
    });
  });

  describe('recordTransactionAudit', () => {
    it('should create an audit log entry', async () => {
      const mockAudit = new AuditLogEntity({
        id: 100,
        fromUserId: 1,
        toUserId: 2,
        amount: 150.0,
        eventType: 'TRANSFER_COMPLETED',
        details: 'Audit test',
        timestamp: new Date(),
      });

      createAuditLogMock.mockResolvedValue(mockAudit);

      const result = await useCases.recordTransactionAudit(
        1,
        2,
        150.0,
        'TRANSFER_COMPLETED',
        'Audit test',
      );

      expect(result).toEqual(mockAudit);
      expect(createAuditLogMock).toHaveBeenCalledWith(
        expect.objectContaining({
          fromUserId: 1,
          toUserId: 2,
          amount: 150.0,
          eventType: 'TRANSFER_COMPLETED',
          details: 'Audit test',
        }),
      );
    });
  });
});
