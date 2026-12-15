import { Injectable, Logger } from '@nestjs/common';
import { createTRPCProxyClient, httpBatchLink } from '@trpc/client';
import {
  UserServiceClientPort,
  UserProfileResponse,
} from '../../../domain/ports/outbound/user-service-client.port';

interface TrpcUserProfilePayload {
  id: number | string;
  name: string;
  email: string;
}

interface UserServiceTrpcProxy {
  getUserById: {
    query: (input: { id: number }) => Promise<TrpcUserProfilePayload>;
  };
}

@Injectable()
export class UserServiceTrpcAdapter implements UserServiceClientPort {
  private readonly logger = new Logger(UserServiceTrpcAdapter.name);
  private readonly client: UserServiceTrpcProxy;

  constructor() {
    const userServiceUrl =
      process.env.USER_SERVICE_URL || 'http://user-service:3002';
    const baseUrl = userServiceUrl.replace(/\/$/, '');
    this.client = createTRPCProxyClient({
      links: [
        httpBatchLink({
          url: `${baseUrl}/trpc`,
        }),
      ],
    }) as unknown as UserServiceTrpcProxy;
  }

  async getUserProfile(userId: number): Promise<UserProfileResponse | null> {
    try {
      const response = await this.client.getUserById.query({
        id: Number(userId),
      });
      return {
        id: Number(response.id),
        name: response.name,
        email: response.email,
      };
    } catch (error: unknown) {
      const message = error instanceof Error ? error.message : 'Unknown error';
      this.logger.warn(
        `Error al consultar perfil del usuario ${userId} vía tRPC: ${message}`,
      );
      return null;
    }
  }
}
