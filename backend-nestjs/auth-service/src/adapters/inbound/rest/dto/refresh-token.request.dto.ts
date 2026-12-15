import { ApiProperty } from '@nestjs/swagger';
import { IsNotEmpty, IsString } from 'class-validator';

export class RefreshTokenRequestDto {
  @ApiProperty({ description: 'JWT Refresh Token emitido en login' })
  @IsString()
  @IsNotEmpty()
  refreshToken: string;
}
