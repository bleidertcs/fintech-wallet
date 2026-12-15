import { Injectable, Logger } from '@nestjs/common';
import {
  PdfGeneratorPort,
  TransactionReceiptData,
} from '../../../domain/ports/pdf-generator.port';
import * as PDFDocument from 'pdfkit';
import * as fs from 'fs';
import * as path from 'path';

@Injectable()
export class PdfKitAdapter implements PdfGeneratorPort {
  private readonly logger = new Logger(PdfKitAdapter.name);

  async generateStatementPdf(jobId: number, userId: number): Promise<string> {
    const dirPath = process.env.STATEMENTS_DIR || '/tmp/statements';
    if (!fs.existsSync(dirPath)) {
      fs.mkdirSync(dirPath, { recursive: true });
    } else {
      try {
        const files = fs.readdirSync(dirPath);
        const now = Date.now();
        for (const file of files) {
          const fp = path.join(dirPath, file);
          const stat = fs.statSync(fp);
          if (now - stat.mtimeMs > 7200000) {
            fs.unlinkSync(fp);
          }
        }
      } catch {
        // Ignorar fallos no críticos
      }
    }

    const fileName = `statement_job_${jobId}.pdf`;
    const filePath = path.join(dirPath, fileName);

    return new Promise((resolve, reject) => {
      try {
        const doc = new PDFDocument({ margin: 50 });
        const writeStream = fs.createWriteStream(filePath);

        doc.pipe(writeStream);

        // Header
        doc
          .fillColor('#0d9488')
          .fontSize(24)
          .text('FINTECH WALLET', { align: 'center' })
          .moveDown(0.5);

        doc
          .fillColor('#333333')
          .fontSize(16)
          .text('EXTRACTO BANCARIO OFICIAL', { align: 'center' })
          .moveDown(1.5);

        // Details
        doc
          .fontSize(12)
          .text(`ID de Trabajo: ${jobId}`)
          .text(`ID de Usuario: ${userId}`)
          .text(`Fecha de Emisión: ${new Date().toLocaleString()}`)
          .moveDown(1);

        doc.moveTo(50, doc.y).lineTo(550, doc.y).stroke('#cccccc').moveDown(1);

        // Table Header
        doc
          .fontSize(12)
          .fillColor('#0f766e')
          .text('Resumen de Cuenta', { underline: true })
          .moveDown(0.5);

        doc
          .fontSize(10)
          .fillColor('#444444')
          .text('Moneda Principal: USD')
          .text('Estado del Extracto: COMPLETO Y VERIFICADO')
          .text('Servicio Emisor: Worker Service (NestJS)')
          .moveDown(2);

        // Footer
        doc
          .fontSize(9)
          .fillColor('#888888')
          .text(
            'Este documento es un comprobante digital generado automáticamente por FinTech Wallet System.',
            50,
            700,
            {
              align: 'center',
            },
          );

        doc.end();

        writeStream.on('finish', () => {
          this.logger.log(`PDF generado correctamente en: ${filePath}`);
          resolve(filePath);
        });

        writeStream.on('error', (err) => {
          this.logger.error(
            `Error en WriteStream de PDF: ${err.message}`,
            err.stack,
          );
          reject(err);
        });
      } catch (error: unknown) {
        const err =
          error instanceof Error
            ? error
            : new Error('Error al construir documento PDFKit');
        this.logger.error(
          `Error al construir documento PDFKit: ${err.message}`,
          err.stack,
        );
        reject(err);
      }
    });
  }

  async generateTransactionReceiptPdf(
    data: TransactionReceiptData,
  ): Promise<Buffer> {
    return new Promise((resolve, reject) => {
      try {
        const doc = new PDFDocument({ margin: 50, size: 'A5' });
        const chunks: Buffer[] = [];

        doc.on('data', (chunk: Buffer) => chunks.push(chunk));
        doc.on('end', () => {
          resolve(Buffer.concat(chunks));
        });
        doc.on('error', (err: Error) => {
          reject(err);
        });

        doc
          .fillColor('#0d9488')
          .fontSize(20)
          .text('FINTECH WALLET', { align: 'center' })
          .moveDown(0.3);

        doc
          .fillColor('#1e293b')
          .fontSize(13)
          .text('COMPROBANTE DE TRANSACCIÓN', { align: 'center' })
          .moveDown(1);

        doc
          .moveTo(50, doc.y)
          .lineTo(370, doc.y)
          .stroke('#cbd5e1')
          .moveDown(0.8);

        const currency = data.currency || 'VES';
        const formattedDate = new Date(data.createdAt).toLocaleString('es-VE');

        doc
          .fillColor('#334155')
          .fontSize(11)
          .text(`Comprobante #: TX-${data.transactionId}`)
          .text(`Estado: ${data.status}`)
          .text(`Fecha y Hora: ${formattedDate}`)
          .moveDown(0.6);

        doc
          .fillColor('#0f766e')
          .fontSize(15)
          .text(`Monto: ${data.amount.toFixed(2)} ${currency}`)
          .moveDown(0.6);

        doc
          .fillColor('#334155')
          .fontSize(10)
          .text(
            `Remitente: ${data.fromName || (data.fromUserId ? `Usuario #${data.fromUserId}` : 'N/D')}`,
          )
          .text(
            `Beneficiario: ${data.toName || (data.toUserId ? `Usuario #${data.toUserId}` : 'N/D')}`,
          )
          .moveDown(1.5);

        doc
          .fillColor('#64748b')
          .fontSize(8)
          .text(
            'Documento digital oficial emitido por Worker Service (FinTech Wallet).',
            { align: 'center' },
          );

        doc.end();
      } catch (error: unknown) {
        reject(
          error instanceof Error
            ? error
            : new Error('Error generando comprobante PDF'),
        );
      }
    });
  }
}
