package pdf

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/worker-service/internal/domain"
	"github.com/go-pdf/fpdf"
)

const statementMaxAge = 2 * time.Hour

// FPDFGenerator implements port.PDFGenerator using pure-Go go-pdf/fpdf.
type FPDFGenerator struct {
	statementsDir string
}

// NewFPDFGenerator constructs an FPDFGenerator rooted at statementsDir.
func NewFPDFGenerator(statementsDir string) *FPDFGenerator {
	if statementsDir == "" {
		statementsDir = filepath.Join(os.TempDir(), "statements")
	}
	return &FPDFGenerator{statementsDir: statementsDir}
}

// StatementsDir returns the base directory where statement PDFs are stored.
func (g *FPDFGenerator) StatementsDir() string {
	return g.statementsDir
}

// GenerateStatementPDF renders an A4 bank statement PDF file on disk and returns its path.
func (g *FPDFGenerator) GenerateStatementPDF(ctx context.Context, jobID, userID int64) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	if err := os.MkdirAll(g.statementsDir, 0o750); err != nil {
		return "", fmt.Errorf("create statements dir: %w", err)
	}
	g.cleanupOldFiles()

	fileName := fmt.Sprintf("statement_job_%d.pdf", jobID)
	filePath := filepath.Join(g.statementsDir, fileName)

	doc := fpdf.New("P", "mm", "A4", "")
	doc.SetMargins(20, 20, 20)
	doc.AddPage()

	tr := doc.UnicodeTranslatorFromDescriptor("")

	doc.SetTextColor(13, 148, 136)
	doc.SetFont("Helvetica", "B", 24)
	doc.CellFormat(0, 12, "FINTECH WALLET", "", 1, "C", false, 0, "")

	doc.SetTextColor(51, 51, 51)
	doc.SetFont("Helvetica", "B", 16)
	doc.CellFormat(0, 10, tr("EXTRACTO BANCARIO OFICIAL"), "", 1, "C", false, 0, "")
	doc.Ln(8)

	doc.SetFont("Helvetica", "", 12)
	doc.CellFormat(0, 7, tr(fmt.Sprintf("ID de Trabajo: %d", jobID)), "", 1, "L", false, 0, "")
	doc.CellFormat(0, 7, tr(fmt.Sprintf("ID de Usuario: %d", userID)), "", 1, "L", false, 0, "")
	doc.CellFormat(0, 7, tr(fmt.Sprintf("Fecha de Emisión: %s", time.Now().Format("02/01/2006 15:04:05"))), "", 1, "L", false, 0, "")
	doc.Ln(5)

	doc.SetDrawColor(204, 204, 204)
	y := doc.GetY()
	doc.Line(20, y, 190, y)
	doc.Ln(6)

	doc.SetTextColor(15, 118, 110)
	doc.SetFont("Helvetica", "BU", 12)
	doc.CellFormat(0, 8, tr("Resumen de Cuenta"), "", 1, "L", false, 0, "")
	doc.Ln(2)

	doc.SetTextColor(68, 68, 68)
	doc.SetFont("Helvetica", "", 10)
	doc.CellFormat(0, 6, tr("Moneda Principal: VES"), "", 1, "L", false, 0, "")
	doc.CellFormat(0, 6, tr("Estado del Extracto: COMPLETO Y VERIFICADO"), "", 1, "L", false, 0, "")
	doc.CellFormat(0, 6, tr("Servicio Emisor: Worker Service (Go)"), "", 1, "L", false, 0, "")

	doc.SetY(260)
	doc.SetTextColor(136, 136, 136)
	doc.SetFont("Helvetica", "", 9)
	doc.CellFormat(0, 6, tr("Este documento es un comprobante digital generado automáticamente por FinTech Wallet System."), "", 1, "C", false, 0, "")

	if err := doc.OutputFileAndClose(filePath); err != nil {
		return "", fmt.Errorf("write statement pdf %s: %w", filePath, err)
	}
	return filePath, nil
}

// GenerateTransactionReceiptPDF renders an A5 individual transaction receipt into memory.
func (g *FPDFGenerator) GenerateTransactionReceiptPDF(ctx context.Context, data domain.TransactionReceiptData) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	doc := fpdf.New("P", "mm", "A5", "")
	doc.SetMargins(15, 15, 15)
	doc.AddPage()

	tr := doc.UnicodeTranslatorFromDescriptor("")

	doc.SetTextColor(13, 148, 136)
	doc.SetFont("Helvetica", "B", 20)
	doc.CellFormat(0, 10, "FINTECH WALLET", "", 1, "C", false, 0, "")

	doc.SetTextColor(30, 41, 59)
	doc.SetFont("Helvetica", "B", 13)
	doc.CellFormat(0, 8, tr("COMPROBANTE DE TRANSACCIÓN"), "", 1, "C", false, 0, "")
	doc.Ln(4)

	doc.SetDrawColor(203, 213, 225)
	y := doc.GetY()
	doc.Line(15, y, 133, y)
	doc.Ln(6)

	currency := data.Currency
	if currency == "" {
		currency = "VES"
	}

	doc.SetTextColor(51, 65, 85)
	doc.SetFont("Helvetica", "", 11)
	doc.CellFormat(0, 6.5, tr(fmt.Sprintf("Comprobante #: TX-%d", data.TransactionID)), "", 1, "L", false, 0, "")
	doc.CellFormat(0, 6.5, tr(fmt.Sprintf("Estado: %s", data.Status)), "", 1, "L", false, 0, "")
	doc.CellFormat(0, 6.5, tr(fmt.Sprintf("Fecha y Hora: %s", data.CreatedAt.Format("02/01/2006 15:04:05"))), "", 1, "L", false, 0, "")
	doc.Ln(4)

	doc.SetTextColor(15, 118, 110)
	doc.SetFont("Helvetica", "B", 15)
	doc.CellFormat(0, 9, tr(fmt.Sprintf("Monto: %s %s", data.Amount.StringFixed(2), currency)), "", 1, "L", false, 0, "")
	doc.Ln(4)

	sender := formatParty(data.FromName, data.FromUserID)
	recipient := formatParty(data.ToName, data.ToUserID)

	doc.SetTextColor(51, 65, 85)
	doc.SetFont("Helvetica", "", 10)
	doc.CellFormat(0, 6, tr(fmt.Sprintf("Remitente: %s", sender)), "", 1, "L", false, 0, "")
	doc.CellFormat(0, 6, tr(fmt.Sprintf("Beneficiario: %s", recipient)), "", 1, "L", false, 0, "")
	doc.Ln(10)

	doc.SetTextColor(100, 116, 139)
	doc.SetFont("Helvetica", "", 8)
	doc.MultiCell(0, 4.5, tr("Documento digital oficial emitido por Worker Service (FinTech Wallet)."), "", "C", false)

	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		return nil, fmt.Errorf("render receipt pdf: %w", err)
	}
	return buf.Bytes(), nil
}

func formatParty(name string, id *int64) string {
	if name != "" {
		return name
	}
	if id != nil && *id > 0 {
		return fmt.Sprintf("Usuario #%d", *id)
	}
	return "N/D"
}

func (g *FPDFGenerator) cleanupOldFiles() {
	entries, err := os.ReadDir(g.statementsDir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-statementMaxAge)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(g.statementsDir, entry.Name()))
		}
	}
}
