package postgres

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSanitizeDSNForPgBouncer(t *testing.T) {
	tests := []struct {
		name              string
		rawURL            string
		wantDSN           string
		wantUsesPgBouncer bool
		wantErr           bool
	}{
		{
			name:              "pgbouncer url with prisma params",
			rawURL:            "postgresql://postgres:12345@pgbouncer-core:6432/transactiondb?schema=public&pgbouncer=true&sslmode=disable",
			wantDSN:           "postgresql://postgres:12345@pgbouncer-core:6432/transactiondb?sslmode=disable",
			wantUsesPgBouncer: true,
		},
		{
			name:              "pgbouncer detected by port 6432 only",
			rawURL:            "postgresql://postgres:12345@localhost:6432/authdb?schema=public",
			wantDSN:           "postgresql://postgres:12345@localhost:6432/authdb",
			wantUsesPgBouncer: true,
		},
		{
			name:              "direct postgres support instance",
			rawURL:            "postgresql://postgres:12345@postgres-support:5432/notificationdb?schema=public",
			wantDSN:           "postgresql://postgres:12345@postgres-support:5432/notificationdb",
			wantUsesPgBouncer: false,
		},
		{
			name:    "empty url returns error",
			rawURL:  "   ",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dsn, usesPgBouncer, err := SanitizeDSNForPgBouncer(tc.rawURL)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantDSN, dsn)
			assert.Equal(t, tc.wantUsesPgBouncer, usesPgBouncer)
		})
	}
}
