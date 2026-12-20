package txclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHTTPTransactionClient_GetTransactionByID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/transactions/10":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":10,"fromUserId":1,"toUserId":2,"amount":75.25,"status":"SUCCESS"}`))
		case "/transactions/404":
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	client := NewHTTPTransactionClient(srv.URL)

	tx, err := client.GetTransactionByID(context.Background(), 10)
	require.NoError(t, err)
	require.NotNil(t, tx)
	assert.Equal(t, int64(10), tx.ID)
	assert.True(t, tx.Amount.Equal(decimal.RequireFromString("75.25")))

	tx, err = client.GetTransactionByID(context.Background(), 404)
	require.NoError(t, err)
	assert.Nil(t, tx)

	_, err = client.GetTransactionByID(context.Background(), 500)
	assert.Error(t, err)
}
