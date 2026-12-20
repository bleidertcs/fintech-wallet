package kafka

import (
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseTransferEvent(t *testing.T) {
	t.Run("root level legacy format", func(t *testing.T) {
		raw := []byte(`{"fromUser":1,"toUser":2,"amount":150.25}`)
		ev, err := ParseTransferEvent(raw)
		require.NoError(t, err)
		require.NotNil(t, ev.FromUserID)
		require.NotNil(t, ev.ToUserID)
		assert.Equal(t, int64(1), *ev.FromUserID)
		assert.Equal(t, int64(2), *ev.ToUserID)
		assert.True(t, ev.Amount.Equal(decimal.RequireFromString("150.25")))
	})

	t.Run("nested data envelope format", func(t *testing.T) {
		raw := []byte(`{"event":"transfer_completed","data":{"sourceUserId":"10","targetUserId":"20","amount":"99.90"}}`)
		ev, err := ParseTransferEvent(raw)
		require.NoError(t, err)
		require.NotNil(t, ev.FromUserID)
		require.NotNil(t, ev.ToUserID)
		assert.Equal(t, int64(10), *ev.FromUserID)
		assert.Equal(t, int64(20), *ev.ToUserID)
		assert.True(t, ev.Amount.Equal(decimal.RequireFromString("99.90")))
	})

	t.Run("invalid JSON returns error", func(t *testing.T) {
		_, err := ParseTransferEvent([]byte(`{not-json`))
		assert.Error(t, err)
	})
}
