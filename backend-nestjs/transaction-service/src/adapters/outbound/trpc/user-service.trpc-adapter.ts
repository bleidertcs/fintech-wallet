import { Injectable, Logger } from '@nestjs/common';
import { ConfigService } from '@nestjs/config';
import { createTRPCProxyClient, httpBatchLink } from '@trpc/client';
import {
  UserServiceClientPort,
  UserResponseDto,
  UpdateBalanceResponseDto,
} from '../../../domain/ports/outbound/user-service-client.port';

interface TrpcUserProfile {
  id: number | string;
  name: string;
  email: string;
  balance: number | string;
  dailyLimit?: number | string;
}

interface UserServiceTrpcProxy {
  getUserById: {
    query: (input: { id: number }) => Promise<TrpcUserProfile>;
  };
  updateBalance: {
    mutate: (input: { id: number; amount: number }) => Promise<boolean>;
  };
}

@Injectable()
export class UserServiceTrpcAdapter implements UserServiceClientPort {
  private readonly logger = new Logger(UserServiceTrpcAdapter.name);
  private readonly client: UserServiceTrpcProxy;

  constructor(private readonly configService: ConfigService) {
    const userServiceUrl = this.configService.get<string>(
      'USER_SERVICE_URL',
      'http://user-service:3002',
    );
    const baseUrl = userServiceUrl.replace(/\/$/, '');
    this.client = createTRPCProxyClient({
      links: [
        httpBatchLink({
          url: `${baseUrl}/trpc`,
        }),
      ],
    }) as unknown as UserServiceTrpcProxy;
  }

  async getUser(userId: number): Promise<UserResponseDto> {
    try {
      const response = await this.client.getUserById.query({
        id: Number(userId),
      });
      return {
        id: Number(response.id),
        name: response.name,
        email: response.email,
        balance: Number(response.balance),
        dailyLimit: Number(response.dailyLimit || 10000),
      };
    } catch (error: unknown) {
      const message = error instanceof Error ? error.message : 'Unknown error';
      this.logger.error(
        `Error al consultar perfil por tRPC para userId=${userId}: ${message}`,
      );
      throw error;
    }
  }

  async updateBalance(
    userId: number,
    amount: number,
  ): Promise<UpdateBalanceResponseDto> {
    try {
      const success = await this.client.updateBalance.mutate({
        id: Number(userId),
        amount,
      });
      return {
        success: Boolean(success),
        message: success
          ? 'Saldo actualizado exitosamente'
          : 'Error actualizando saldo',
      };
    } catch (error: unknown) {
      const message = error instanceof Error ? error.message : 'Unknown error';
      this.logger.error(
        `Error al actualizar saldo por tRPC para userId=${userId}: ${message}`,
      );
      throw error;
    }
  }
}
