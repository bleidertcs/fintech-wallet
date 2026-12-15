import { ApiProperty, ApiPropertyOptional } from '@nestjs/swagger';
import {
  IsInt,
  IsNumber,
  IsOptional,
  IsPositive,
  IsString,
  Max,
  Min,
} from 'class-validator';

export class CreateQrIntentDto {
  @ApiProperty({ description: 'ID del usuario receptor del cobro', example: 2 })
  @IsInt()
  @IsPositive()
  recipientId: number;

  @ApiPropertyOptional({
    description: 'Monto fijo sugerido/bloqueado para el QR',
    example: 150,
  })
  @IsOptional()
  @IsNumber()
  @IsPositive()
  amount?: number;

  @ApiPropertyOptional({ description: 'Código de moneda', example: 'VES' })
  @IsOptional()
  @IsString()
  currency?: string;

  @ApiPropertyOptional({
    description: 'Concepto del pago QR',
    example: 'Cobro café',
  })
  @IsOptional()
  @IsString()
  description?: string;

  @ApiPropertyOptional({
    description: 'Tiempo de vida del QR en segundos (30-1800)',
    example: 300,
  })
  @IsOptional()
  @IsInt()
  @Min(30)
  @Max(1800)
  ttlSeconds?: number;
}

export class QrIntentResponseDto {
  @ApiProperty()
  intentId: string;

  @ApiProperty()
  recipientId: number;

  @ApiPropertyOptional()
  amount?: number;

  @ApiProperty()
  currency: string;

  @ApiPropertyOptional()
  description?: string;

  @ApiProperty()
  singleUse: boolean;

  @ApiProperty()
  createdAt: string;

  @ApiProperty()
  expiresAt: string;
}
