package txclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/worker-service/internal/domain"
)

// HTTPTransactionClient implements port.TransactionFetcher over HTTP.
type HTTPTransactionClient struct {
	baseURL string
	client  *http.Client
}

// NewHTTPTransactionClient constructs a client pointing to transaction-service.
func NewHTTPTransactionClient(baseURL string) *HTTPTransactionClient {
	return &HTTPTransactionClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		client: &http.Client{
			Timeout: 2500 * time.Millisecond,
		},
	}
}

// GetTransactionByID fetches GET {baseURL}/transactions/{id}. Returns (nil, nil) on 404.
func (c *HTTPTransactionClient) GetTransactionByID(ctx context.Context, transactionID int64) (*domain.RemoteTransaction, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()

	url := fmt.Sprintf("%s/transactions/%d", c.baseURL, transactionID)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build transaction request: %w", err)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch transaction %d: %w", transactionID, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("transaction-service returned status %d", resp.StatusCode)
	}

	var tx domain.RemoteTransaction
	if err := json.NewDecoder(resp.Body).Decode(&tx); err != nil {
		return nil, fmt.Errorf("decode transaction %d: %w", transactionID, err)
	}
	return &tx, nil
}
