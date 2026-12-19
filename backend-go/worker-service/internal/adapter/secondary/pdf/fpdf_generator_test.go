package pdf

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/worker-service/internal/domain"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFPDFGenerator_StatementAndReceipt(t *testing.T) {
	gen := NewFPDFGenerator(t.TempDir())

	path, err := gen.GenerateStatementPDF(context.Background(), 12, 34)
	require.NoError(t, err)

	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.True(t, bytes.HasPrefix(content, []byte("%PDF-")), "expected valid PDF header for statement")

	fromID := int64(1)
	toID := int64(2)
	receipt, err := gen.GenerateTransactionReceiptPDF(context.Background(), domain.TransactionReceiptData{
		TransactionID: 55,
		FromUserID:    &fromID,
		ToUserID:      &toID,
		FromName:      "Alice Pérez",
		ToName:        "Bob Gómez",
		Amount:        decimal.RequireFromString("250.75"),
		Currency:      "VES",
		Status:        "SUCCESS",
		CreatedAt:     time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	assert.True(t, bytes.HasPrefix(receipt, []byte("%PDF-")), "expected valid PDF header for receipt")
}
