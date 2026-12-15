import { Injectable, Inject, Logger } from '@nestjs/common';
import { ConfigType } from '@nestjs/config';
import { createTRPCProxyClient, httpBatchLink } from '@trpc/client';
import { appConfig } from '../../../infrastructure/config/app.config';
import { UserProfileClientPort } from '../../../domain/ports/outbound/user-profile.client.port';

interface UserProfileTrpcProxy {
  updateBalance: {
    mutate: (input: { id: number; amount: number }) => Promise<unknown>;
  };
}

@Injectable()
export class UserProfileTrpcClient implements UserProfileClientPort {
  private readonly logger = new Logger(UserProfileTrpcClient.name);
  private readonly client: UserProfileTrpcProxy;

  constructor(
    @Inject(appConfig.KEY)
    private readonly config: ConfigType<typeof appConfig>,
  ) {
    const baseUrl = this.config.services.userServiceUrl.replace(/\/$/, '');
    this.client = createTRPCProxyClient({
      links: [
        httpBatchLink({
          url: `${baseUrl}/trpc`,
        }),
      ],
    }) as unknown as UserProfileTrpcProxy;
  }

  async createUserProfile(
    userId: bigint,
    _name: string,
    email: string,
  ): Promise<void> {
    try {
      await this.client.updateBalance.mutate({
        id: Number(userId),
        amount: 10000.0,
      });
      this.logger.log(
        `Perfil inicializado vía tRPC para usuario ${userId} (${email})`,
      );
    } catch (error: unknown) {
      const message = error instanceof Error ? error.message : String(error);
      this.logger.warn(`Fallback o notificación tRPC: ${message}`);
    }
  }
}
