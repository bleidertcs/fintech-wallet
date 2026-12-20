package kafkaadapter

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseTransferEvent_DualEnvelopes(t *testing.T) {
	// Nested envelope.data format
	id, ev, err := ParseTransferEvent([]byte(`{"eventId":"e1","data":{"fromUser":1,"toUser":2,"amount":150.5}}`), "fb")
	require.NoError(t, err)
	assert.Equal(t, "e1", id)
	assert.Equal(t, int64(1), ev.FromUser)
	assert.Equal(t, int64(2), ev.ToUser)
	assert.Equal(t, "150.50", ev.Amount.StringFixed(2))

	// Root-level legacy format
	id2, ev2, err := ParseTransferEvent([]byte(`{"fromUser":"3","toUser":"4","amount":"99.95"}`), "fallback-id")
	require.NoError(t, err)
	assert.Equal(t, "fallback-id", id2)
	assert.Equal(t, int64(3), ev2.FromUser)
	assert.Equal(t, int64(4), ev2.ToUser)
	assert.Equal(t, "99.95", ev2.Amount.StringFixed(2))
}
