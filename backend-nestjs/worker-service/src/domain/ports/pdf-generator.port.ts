export const PDF_GENERATOR_PORT = Symbol('PDF_GENERATOR_PORT');

export interface TransactionReceiptData {
  transactionId: number;
  fromUserId?: number;
  toUserId?: number;
  fromName?: string;
  toName?: string;
  amount: number;
  currency?: string;
  status: string;
  createdAt: Date | string;
}

export interface PdfGeneratorPort {
  generateStatementPdf(jobId: number, userId: number): Promise<string>;
  generateTransactionReceiptPdf(data: TransactionReceiptData): Promise<Buffer>;
}
