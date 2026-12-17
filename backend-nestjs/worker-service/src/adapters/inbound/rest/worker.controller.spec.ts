import { Test, TestingModule } from '@nestjs/testing';
import { Response } from 'express';
import { WorkerController } from './worker.controller';
import {
  WORKER_SERVICE_PORT,
  WorkerServicePort,
} from '../../../domain/ports/worker-service.port';
import { StatementJobEntity } from '../../../domain/entities/statement-job.entity';
import { AuditLogEntity } from '../../../domain/entities/audit-log.entity';

describe('WorkerController', () => {
  let controller: WorkerController;
  let requestStatementMock: jest.Mock;
  let getJobMock: jest.Mock;
  let getAuditLogsForUserMock: jest.Mock;

  beforeEach(async () => {
    requestStatementMock = jest.fn();
    getJobMock = jest.fn();
    getAuditLogsForUserMock = jest.fn();

    const mockService: Partial<jest.Mocked<WorkerServicePort>> = {
      requestStatement: requestStatementMock,
      getJob: getJobMock,
      getJobsByUser: jest.fn(),
      getAuditLogsForUser: getAuditLogsForUserMock,
      recordTransactionAudit: jest.fn(),
      generateTransactionReceipt: jest
        .fn()
        .mockResolvedValue(Buffer.from('%PDF-1.4 mock')),
    };

    const module: TestingModule = await Test.createTestingModule({
      controllers: [WorkerController],
      providers: [
        {
          provide: WORKER_SERVICE_PORT,
          useValue: mockService,
        },
      ],
    }).compile();

    controller = module.get<WorkerController>(WorkerController);
  });

  it('should be defined', () => {
    expect(controller).toBeDefined();
  });

  describe('requestStatement', () => {
    it('should call workerService.requestStatement with userId', async () => {
      const mockJob = new StatementJobEntity({
        id: 1,
        userId: 5,
        status: 'PENDING',
      });
      requestStatementMock.mockResolvedValue(mockJob);

      const result = await controller.requestStatement({ userId: 5 });
      expect(result).toEqual(mockJob);
      expect(requestStatementMock).toHaveBeenCalledWith(5);
    });
  });

  describe('getStatementStatus', () => {
    it('should call workerService.getJob with jobId', async () => {
      const mockJob = new StatementJobEntity({
        id: 2,
        userId: 5,
        status: 'COMPLETED',
      });
      getJobMock.mockResolvedValue(mockJob);

      const result = await controller.getStatementStatus('2');
      expect(result).toEqual(mockJob);
      expect(getJobMock).toHaveBeenCalledWith(2);
    });
  });

  describe('getAuditLogsByUser', () => {
    it('should call workerService.getAuditLogsForUser with userId', async () => {
      const mockAudit = [
        new AuditLogEntity({
          id: 1,
          fromUserId: 5,
          amount: 100,
          eventType: 'TRANSFER_COMPLETED',
        }),
      ];
      getAuditLogsForUserMock.mockResolvedValue(mockAudit);

      const result = await controller.getAuditLogsByUser(5);
      expect(result).toEqual(mockAudit);
      expect(getAuditLogsForUserMock).toHaveBeenCalledWith(5);
    });
  });

  describe('downloadTransactionReceipt', () => {
    it('should return PDF headers and buffer for transaction receipt', async () => {
      const setHeaderMock = jest.fn();
      const sendMock = jest.fn();
      const mockRes = {
        setHeader: setHeaderMock,
        send: sendMock,
      } as unknown as Response;

      await controller.downloadTransactionReceipt(77, mockRes, '1', '2', '120');

      expect(setHeaderMock).toHaveBeenCalledWith(
        'Content-Type',
        'application/pdf',
      );
      expect(setHeaderMock).toHaveBeenCalledWith(
        'Content-Disposition',
        'attachment; filename="receipt_tx_77.pdf"',
      );
      expect(sendMock).toHaveBeenCalledWith(expect.any(Buffer));
    });
  });
});
