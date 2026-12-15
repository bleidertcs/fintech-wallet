import { Test, TestingModule } from '@nestjs/testing';
import { NotificationController } from './notification.controller';
import {
  NOTIFICATION_SERVICE_PORT,
  NotificationServicePort,
} from '../../../domain/ports/inbound/notification-service.port';
import { NotificationEntity } from '../../../domain/entities/notification.entity';

describe('NotificationController', () => {
  let controller: NotificationController;
  let getUserNotificationsMock: jest.Mock;
  let markAsReadMock: jest.Mock;
  let getUnreadCountMock: jest.Mock;

  beforeEach(async () => {
    getUserNotificationsMock = jest.fn();
    markAsReadMock = jest.fn();
    getUnreadCountMock = jest.fn();

    const mockNotificationService: NotificationServicePort = {
      processTransferNotification: jest.fn(),
      getUserNotifications: getUserNotificationsMock,
      markAsRead: markAsReadMock,
      getUnreadCount: getUnreadCountMock,
    };

    const module: TestingModule = await Test.createTestingModule({
      controllers: [NotificationController],
      providers: [
        {
          provide: NOTIFICATION_SERVICE_PORT,
          useValue: mockNotificationService,
        },
      ],
    }).compile();

    controller = module.get<NotificationController>(NotificationController);
  });

  it('debe estar definido', () => {
    expect(controller).toBeDefined();
  });

  describe('getUserNotifications', () => {
    it('debe llamar al servicio y retornar notificaciones', async () => {
      const mockResult = [
        new NotificationEntity({
          id: 1,
          userId: 2,
          type: 'TRANSFER_SENT',
          message: 'Test',
          amount: 10,
          read: false,
          createdAt: new Date(),
        }),
      ];
      getUserNotificationsMock.mockResolvedValue(mockResult);

      const res = await controller.getUserNotifications(2);
      expect(res).toEqual(mockResult);
      expect(getUserNotificationsMock).toHaveBeenCalledWith(2);
    });
  });

  describe('markAsRead', () => {
    it('debe llamar al servicio y retornar la notificación actualizada', async () => {
      const mockResult = new NotificationEntity({
        id: 5,
        userId: 2,
        type: 'TRANSFER_SENT',
        message: 'Test',
        amount: 10,
        read: true,
        createdAt: new Date(),
      });
      markAsReadMock.mockResolvedValue(mockResult);

      const res = await controller.markAsRead(5);
      expect(res).toEqual(mockResult);
      expect(markAsReadMock).toHaveBeenCalledWith(5);
    });
  });

  describe('getUnreadCount', () => {
    it('debe retornar { unreadCount }', async () => {
      getUnreadCountMock.mockResolvedValue({
        unreadCount: 3,
      });

      const res = await controller.getUnreadCount(2);
      expect(res).toEqual({ unreadCount: 3 });
      expect(getUnreadCountMock).toHaveBeenCalledWith(2);
    });
  });
});
