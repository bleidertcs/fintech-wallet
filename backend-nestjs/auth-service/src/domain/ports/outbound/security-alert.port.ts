export const SECURITY_ALERT_PORT = Symbol('SECURITY_ALERT_PORT');

export type SecurityAlertType =
  'ACCOUNT_LOCKED_BRUTE_FORCE' | 'REFRESH_TOKEN_REUSE_DETECTED';

export interface SecurityAlertEvent {
  type: SecurityAlertType;
  email: string;
  userId?: string;
  ip?: string;
  userAgent?: string;
  occurredAt: string;
  details?: string;
}

export interface SecurityAlertPort {
  publishSecurityAlert(event: SecurityAlertEvent): Promise<void>;
}
