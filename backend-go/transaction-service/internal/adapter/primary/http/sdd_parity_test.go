package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/transaction-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/transaction-service/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- Thread-safe in-memory fakes for all hexagonal ports ---

type fakeRepo struct {
	mu       sync.Mutex
	nextTxID int64
	nextMRID int64
	txs      []domain.Transaction
	mrs      map[int64]domain.MoneyRequest
	outbox   []domain.OutboxEvent
	idem     map[string]domain.IdempotencyRecord
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		nextTxID: 1,
		nextMRID: 1,
		mrs:      make(map[int64]domain.MoneyRequest),
		idem:     make(map[string]domain.IdempotencyRecord),
	}
}

func (r *fakeRepo) CommitTransfer(_ context.Context, tx domain.Transaction, outbox domain.OutboxEvent, idem *domain.IdempotencyRecord) (domain.Transaction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if idem != nil {
		k := strconv.FormatInt(idem.UserID, 10) + ":" + idem.Key
		if _, exists := r.idem[k]; exists {
			return domain.Transaction{}, domain.ErrDuplicateIdem
		}
		r.idem[k] = *idem
	}
	tx.ID = r.nextTxID
	r.nextTxID++
	r.txs = append(r.txs, tx)

	txIDStr := strconv.FormatInt(tx.ID, 10)
	outbox.AggregateID = txIDStr
	var ev domain.DualTransferEvent
	if err := json.Unmarshal(outbox.Payload, &ev); err == nil {
		ev.TransactionID = txIDStr
		ev.Data.TransactionID = txIDStr
		outbox.Payload, _ = json.Marshal(ev)
	}
	r.outbox = append(r.outbox, outbox)
	return tx, nil
}

func (r *fakeRepo) FindTransactionByID(_ context.Context, id int64) (domain.Transaction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, tx := range r.txs {
		if tx.ID == id {
			return tx, nil
		}
	}
	return domain.Transaction{}, domain.ErrTxNotFound
}

func (r *fakeRepo) FindTransactionsByUser(_ context.Context, userID int64) ([]domain.Transaction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.Transaction
	for i := len(r.txs) - 1; i >= 0; i-- {
		tx := r.txs[i]
		if tx.FromUserID == userID || tx.ToUserID == userID {
			out = append(out, tx)
		}
	}
	return out, nil
}

func (r *fakeRepo) FindAllTransactions(_ context.Context) ([]domain.Transaction, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.Transaction
	for i := len(r.txs) - 1; i >= 0; i-- {
		out = append(out, r.txs[i])
	}
	return out, nil
}

func (r *fakeRepo) IdempotencyExists(_ context.Context, userID int64, key string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.idem[strconv.FormatInt(userID, 10)+":"+key]
	return ok, nil
}

func (r *fakeRepo) CreateMoneyRequest(_ context.Context, req domain.MoneyRequest) (domain.MoneyRequest, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	req.ID = r.nextMRID
	r.nextMRID++
	r.mrs[req.ID] = req
	return req, nil
}

func (r *fakeRepo) FindMoneyRequestByID(_ context.Context, id int64) (domain.MoneyRequest, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	req, ok := r.mrs[id]
	if !ok {
		return domain.MoneyRequest{}, domain.ErrRequestNotFound
	}
	return req, nil
}

func (r *fakeRepo) FindMoneyRequestsByUser(_ context.Context, userID int64) ([]domain.MoneyRequest, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.MoneyRequest
	for _, req := range r.mrs {
		if req.RequesterID == userID || req.TargetID == userID {
			out = append(out, req)
		}
	}
	return out, nil
}

func (r *fakeRepo) UpdateMoneyRequestStatus(_ context.Context, id int64, expected, next string) (domain.MoneyRequest, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	req, ok := r.mrs[id]
	if !ok {
		return domain.MoneyRequest{}, domain.ErrRequestNotFound
	}
	if req.Status == expected {
		req.Status = next
		r.mrs[id] = req
	}
	return req, nil
}

func (r *fakeRepo) ClaimPendingOutboxEvents(_ context.Context, limit int) ([]domain.OutboxEvent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.OutboxEvent
	for _, ev := range r.outbox {
		if (ev.Status == domain.OutboxStatusPending || ev.Status == domain.OutboxStatusFailed) && len(out) < limit {
			out = append(out, ev)
		}
	}
	return out, nil
}

func (r *fakeRepo) MarkOutboxPublished(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.outbox {
		if r.outbox[i].ID == id {
			r.outbox[i].Status = domain.OutboxStatusPub
			now := time.Now().UTC()
			r.outbox[i].ProcessedAt = &now
		}
	}
	return nil
}

func (r *fakeRepo) MarkOutboxFailed(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.outbox {
		if r.outbox[i].ID == id {
			r.outbox[i].Status = domain.OutboxStatusFailed
		}
	}
	return nil
}

type fakeUsers struct {
	mu           sync.Mutex
	profiles     map[int64]domain.UserProfile
	failCreditID int64
	calls        int64
}

func newFakeUsers(initial ...domain.UserProfile) *fakeUsers {
	m := make(map[int64]domain.UserProfile, len(initial))
	for _, p := range initial {
		m[p.ID] = p
	}
	return &fakeUsers{profiles: m}
}

func (u *fakeUsers) GetUserByID(_ context.Context, id int64) (domain.UserProfile, error) {
	atomic.AddInt64(&u.calls, 1)
	u.mu.Lock()
	defer u.mu.Unlock()
	p, ok := u.profiles[id]
	if !ok {
		return domain.UserProfile{}, domain.ErrUserNotFound
	}
	return p, nil
}

func (u *fakeUsers) UpdateBalance(_ context.Context, id int64, delta decimal.Decimal) (bool, domain.UserProfile, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.failCreditID == id && delta.IsPositive() {
		return false, domain.UserProfile{}, errors.New("simulated credit outage")
	}
	p, ok := u.profiles[id]
	if !ok {
		return false, domain.UserProfile{}, domain.ErrUserNotFound
	}
	next := p.Balance.Add(delta)
	if next.IsNegative() {
		return false, p, domain.ErrInsufficientFunds
	}
	p.Balance = next
	u.profiles[id] = p
	return true, p, nil
}

type fakeIdemStore struct {
	mu   sync.Mutex
	data map[string]string
}

func newFakeIdemStore() *fakeIdemStore {
	return &fakeIdemStore{data: make(map[string]string)}
}

func (s *fakeIdemStore) Acquire(_ context.Context, key string, _ time.Duration) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.data[key]; exists {
		return false, nil
	}
	s.data[key] = "PROCESSING"
	return true, nil
}

func (s *fakeIdemStore) MarkProcessed(_ context.Context, key string, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[key] = "PROCESSED"
	return nil
}

func (s *fakeIdemStore) Release(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data, key)
	return nil
}

type fakeQRStore struct {
	mu   sync.Mutex
	data map[string]domain.QRIntent
}

func newFakeQRStore() *fakeQRStore {
	return &fakeQRStore{data: make(map[string]domain.QRIntent)}
}

func (q *fakeQRStore) Save(_ context.Context, intent domain.QRIntent, _ time.Duration) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.data[intent.IntentID] = intent
	return nil
}

func (q *fakeQRStore) Get(_ context.Context, id string) (domain.QRIntent, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	it, ok := q.data[id]
	if !ok {
		return domain.QRIntent{}, domain.ErrQRIntentNotFound
	}
	return it, nil
}

func (q *fakeQRStore) Consume(_ context.Context, id string) (domain.QRIntent, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	it, ok := q.data[id]
	delete(q.data, id)
	if !ok {
		return domain.QRIntent{}, domain.ErrQRIntentNotFound
	}
	return it, nil
}

type fakePublisher struct {
	mu     sync.Mutex
	events []domain.DualTransferEvent
}

func (p *fakePublisher) Publish(_ context.Context, _, _ string, payload []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	var ev domain.DualTransferEvent
	if err := json.Unmarshal(payload, &ev); err != nil {
		return err
	}
	p.events = append(p.events, ev)
	return nil
}

type testEnv struct {
	router chi.Router
	repo   *fakeRepo
	users  *fakeUsers
	idem   *fakeIdemStore
	qr     *fakeQRStore
	pub    *fakePublisher
	relay  *service.OutboxRelay
}

func newTestEnv(profiles ...domain.UserProfile) *testEnv {
	repo := newFakeRepo()
	users := newFakeUsers(profiles...)
	idem := newFakeIdemStore()
	qr := newFakeQRStore()
	pub := &fakePublisher{}
	relay := service.NewOutboxRelay(repo, pub, "transfer_completed", nil)
	svc := service.NewTransactionService(repo, users, idem, qr, relay, nil)
	r := chi.NewRouter()
	NewHandler(svc).RegisterRoutes(r)
	return &testEnv{router: r, repo: repo, users: users, idem: idem, qr: qr, pub: pub, relay: relay}
}

func doJSON(r chi.Router, method, path, body, idemKey string) *httptest.ResponseRecorder {
	var reader *bytes.Buffer
	if body != "" {
		reader = bytes.NewBufferString(body)
	} else {
		reader = &bytes.Buffer{}
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	if idemKey != "" {
		req.Header.Set("X-Idempotency-Key", idemKey)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestSDD_TransferScenarios(t *testing.T) {
	u1 := domain.UserProfile{ID: 1, Name: "Alice", Balance: decimal.RequireFromString("10000.00"), Currency: "VES"}
	u2 := domain.UserProfile{ID: 2, Name: "Bob", Balance: decimal.RequireFromString("10000.00"), Currency: "VES"}
	u3 := domain.UserProfile{ID: 3, Name: "Carol", Balance: decimal.RequireFromString("500.00"), Currency: "VES"}

	t.Run("SCN-TX-01 & SCN-TX-02: successful transfer, dual Kafka envelope, sequential idempotency", func(t *testing.T) {
		env := newTestEnv(u1, u2)
		rec := doJSON(env.router, http.MethodPost, "/transactions/transfer", `{"fromUserId":1,"toUserId":2,"amount":250.75}`, "k-1")
		require.Equal(t, http.StatusOK, rec.Code)

		var resp map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, float64(250.75), resp["amount"])
		assert.Equal(t, "SUCCESS", resp["status"])
		assert.Equal(t, "PROCESSED", env.idem.data["k-1"])
		assert.True(t, env.users.profiles[1].Balance.Equal(decimal.RequireFromString("9749.25")))
		assert.True(t, env.users.profiles[2].Balance.Equal(decimal.RequireFromString("10250.75")))

		env.relay.FlushOnce(context.Background())
		require.Len(t, env.pub.events, 1)
		ev := env.pub.events[0]
		assert.Equal(t, int64(1), ev.FromUser)
		assert.Equal(t, int64(2), ev.ToUser)
		assert.Equal(t, float64(250.75), ev.Amount)
		assert.Equal(t, ev.FromUser, ev.Data.FromUser)
		assert.Equal(t, ev.TransactionID, ev.Data.TransactionID)

		// SCN-TX-02 replay
		dup := doJSON(env.router, http.MethodPost, "/transactions/transfer", `{"fromUserId":1,"toUserId":2,"amount":250.75}`, "k-1")
		assert.Equal(t, http.StatusBadRequest, dup.Code)
		assert.Contains(t, dup.Body.String(), "Solicitud duplicada procesada previamente")
		assert.True(t, env.users.profiles[1].Balance.Equal(decimal.RequireFromString("9749.25")))
	})

	t.Run("SCN-TX-03: 10 concurrent transfers with same idempotency key -> exactly 1 succeeds", func(t *testing.T) {
		env := newTestEnv(u1, u2)
		var wg sync.WaitGroup
		var okCount, errCount int32

		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				rec := doJSON(env.router, http.MethodPost, "/transactions/transfer", `{"fromUserId":1,"toUserId":2,"amount":100.0}`, "k-race")
				switch rec.Code {
				case http.StatusOK:
					atomic.AddInt32(&okCount, 1)
				case http.StatusBadRequest:
					atomic.AddInt32(&errCount, 1)
				}
			}()
		}
		wg.Wait()
		assert.Equal(t, int32(1), okCount)
		assert.Equal(t, int32(9), errCount)
		assert.True(t, env.users.profiles[1].Balance.Equal(decimal.RequireFromString("9900.00")))
	})

	t.Run("SCN-TX-04: body idempotency fallback & sourceUserId/targetUserId aliases", func(t *testing.T) {
		env := newTestEnv(u1, u2)
		rec1 := doJSON(env.router, http.MethodPost, "/transactions/transfer", `{"sourceUserId":1,"targetUserId":2,"amount":50,"idempotencyKey":"k-body"}`, "")
		assert.Equal(t, http.StatusOK, rec1.Code)
		rec2 := doJSON(env.router, http.MethodPost, "/transactions/transfer", `{"sourceUserId":1,"targetUserId":2,"amount":50,"idempotencyKey":"k-body"}`, "")
		assert.Equal(t, http.StatusBadRequest, rec2.Code)
	})

	t.Run("SCN-TX-05: self-transfer rejected without calling user-service", func(t *testing.T) {
		env := newTestEnv(u1)
		rec := doJSON(env.router, http.MethodPost, "/transactions/transfer", `{"fromUserId":1,"toUserId":1,"amount":100}`, "")
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Contains(t, rec.Body.String(), "No puedes realizar una transferencia a ti mismo")
		assert.Equal(t, int64(0), atomic.LoadInt64(&env.users.calls))
	})

	t.Run("SCN-TX-06: rejects non-positive amount and unknown JSON fields", func(t *testing.T) {
		env := newTestEnv(u1, u2)
		assert.Equal(t, http.StatusBadRequest, doJSON(env.router, http.MethodPost, "/transactions/transfer", `{"fromUserId":1,"toUserId":2,"amount":0}`, "").Code)
		assert.Equal(t, http.StatusBadRequest, doJSON(env.router, http.MethodPost, "/transactions/transfer", `{"fromUserId":1,"toUserId":2,"amount":-10}`, "").Code)
		assert.Equal(t, http.StatusBadRequest, doJSON(env.router, http.MethodPost, "/transactions/transfer", `{"fromUserId":1,"toUserId":2,"amount":10,"hack":true}`, "").Code)
	})

	t.Run("SCN-TX-07: missing sender returns 404 and releases Redis lock", func(t *testing.T) {
		env := newTestEnv(u2)
		rec := doJSON(env.router, http.MethodPost, "/transactions/transfer", `{"fromUserId":9999,"toUserId":2,"amount":10}`, "k-404")
		assert.Equal(t, http.StatusNotFound, rec.Code)
		_, stillLocked := env.idem.data["k-404"]
		assert.False(t, stillLocked)
	})

	t.Run("SCN-TX-08: insufficient funds returns 400 and releases Redis lock", func(t *testing.T) {
		low := domain.UserProfile{ID: 1, Name: "Low", Balance: decimal.RequireFromString("40.00"), Currency: "VES"}
		env := newTestEnv(low, u2)
		rec := doJSON(env.router, http.MethodPost, "/transactions/transfer", `{"fromUserId":1,"toUserId":2,"amount":100}`, "k-insuf")
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Contains(t, rec.Body.String(), "Saldo insuficiente")
		_, stillLocked := env.idem.data["k-insuf"]
		assert.False(t, stillLocked)
	})

	t.Run("SCN-TX-09: credit failure triggers SAGA compensation and releases lock", func(t *testing.T) {
		s1 := domain.UserProfile{ID: 1, Name: "S", Balance: decimal.RequireFromString("1000.00"), Currency: "VES"}
		env := newTestEnv(s1, u2)
		env.users.failCreditID = 2
		rec := doJSON(env.router, http.MethodPost, "/transactions/transfer", `{"fromUserId":1,"toUserId":2,"amount":200}`, "k-saga")
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Contains(t, rec.Body.String(), "transferencia revertida")
		assert.True(t, env.users.profiles[1].Balance.Equal(decimal.RequireFromString("1000.00")))
		assert.Empty(t, env.repo.txs)
		_, stillLocked := env.idem.data["k-saga"]
		assert.False(t, stillLocked)
	})

	t.Run("SCN-TX-10 & SCN-TX-11: history empty [], descending order, and GET /transactions/:id", func(t *testing.T) {
		env := newTestEnv(u1, u2, u3)
		emptyRec := doJSON(env.router, http.MethodGet, "/transactions/user/3", "", "")
		assert.Equal(t, http.StatusOK, emptyRec.Code)
		assert.Equal(t, "[]\n", emptyRec.Body.String())

		doJSON(env.router, http.MethodPost, "/transactions/transfer", `{"fromUserId":1,"toUserId":2,"amount":10}`, "")
		doJSON(env.router, http.MethodPost, "/transactions/transfer", `{"fromUserId":1,"toUserId":2,"amount":20}`, "")

		histRec := doJSON(env.router, http.MethodGet, "/transactions/user/1", "", "")
		var txs []domain.TransferResponseDTO
		require.NoError(t, json.Unmarshal(histRec.Body.Bytes(), &txs))
		require.Len(t, txs, 2)
		assert.Equal(t, float64(20), txs[0].Amount)
		assert.Equal(t, float64(10), txs[1].Amount)

		assert.Equal(t, http.StatusOK, doJSON(env.router, http.MethodGet, "/transactions/1", "", "").Code)
		assert.Equal(t, http.StatusNotFound, doJSON(env.router, http.MethodGet, "/transactions/9999", "", "").Code)
	})
}

func TestSDD_MoneyRequestScenarios(t *testing.T) {
	u1 := domain.UserProfile{ID: 1, Name: "Req", Balance: decimal.RequireFromString("1000.00"), Currency: "VES"}
	u2 := domain.UserProfile{ID: 2, Name: "Pay", Balance: decimal.RequireFromString("1000.00"), Currency: "VES"}

	t.Run("SCN-MR-01 & SCN-MR-02: create with null message, reject self & missing user", func(t *testing.T) {
		env := newTestEnv(u1, u2)
		rec := doJSON(env.router, http.MethodPost, "/transactions/request", `{"requesterId":1,"targetId":2,"amount":300,"message":null}`, "")
		require.Equal(t, http.StatusCreated, rec.Code)
		var dto domain.MoneyRequestDTO
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &dto))
		assert.Equal(t, "PENDING", dto.Status)
		assert.Equal(t, float64(300), dto.Amount)

		assert.Equal(t, http.StatusBadRequest, doJSON(env.router, http.MethodPost, "/transactions/request", `{"requesterId":1,"targetId":1,"amount":10}`, "").Code)
		assert.Equal(t, http.StatusNotFound, doJSON(env.router, http.MethodPost, "/transactions/request", `{"requesterId":1,"targetId":9999,"amount":10}`, "").Code)
	})

	t.Run("SCN-MR-03: accept transfers target -> requester and marks ACCEPTED", func(t *testing.T) {
		env := newTestEnv(u1, u2)
		createRec := doJSON(env.router, http.MethodPost, "/transactions/request", `{"requesterId":1,"targetId":2,"amount":400}`, "")
		require.Equal(t, http.StatusCreated, createRec.Code)

		acceptRec := doJSON(env.router, http.MethodPut, "/transactions/requests/1/accept", "", "")
		require.Equal(t, http.StatusOK, acceptRec.Code)
		var tx domain.TransferResponseDTO
		require.NoError(t, json.Unmarshal(acceptRec.Body.Bytes(), &tx))
		assert.Equal(t, int64(2), tx.FromUserID)
		assert.Equal(t, int64(1), tx.ToUserID)
		assert.Equal(t, float64(400), tx.Amount)
		assert.True(t, env.users.profiles[2].Balance.Equal(decimal.RequireFromString("600.00")))
		assert.True(t, env.users.profiles[1].Balance.Equal(decimal.RequireFromString("1400.00")))
		assert.Equal(t, "ACCEPTED", env.repo.mrs[1].Status)
	})

	t.Run("SCN-MR-04: failed accept keeps request PENDING", func(t *testing.T) {
		poor := domain.UserProfile{ID: 2, Name: "Poor", Balance: decimal.RequireFromString("100.00"), Currency: "VES"}
		env := newTestEnv(u1, poor)
		doJSON(env.router, http.MethodPost, "/transactions/request", `{"requesterId":1,"targetId":2,"amount":5000}`, "")

		rec := doJSON(env.router, http.MethodPut, "/transactions/requests/1/accept", "", "")
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "PENDING", env.repo.mrs[1].Status)
	})

	t.Run("SCN-MR-05: reject then accept fails as terminal state", func(t *testing.T) {
		env := newTestEnv(u1, u2)
		doJSON(env.router, http.MethodPost, "/transactions/request", `{"requesterId":1,"targetId":2,"amount":100}`, "")

		rej := doJSON(env.router, http.MethodPut, "/transactions/requests/1/reject", "", "")
		assert.Equal(t, http.StatusOK, rej.Code)
		assert.Equal(t, "REJECTED", env.repo.mrs[1].Status)

		acc := doJSON(env.router, http.MethodPut, "/transactions/requests/1/accept", "", "")
		assert.Equal(t, http.StatusBadRequest, acc.Code)
		assert.Contains(t, acc.Body.String(), "REJECTED")
	})
}

func TestSDD_QRIntentScenarios(t *testing.T) {
	u1 := domain.UserProfile{ID: 1, Name: "Buyer", Balance: decimal.RequireFromString("1000.00"), Currency: "VES"}
	u2 := domain.UserProfile{ID: 2, Name: "Merchant", Balance: decimal.RequireFromString("1000.00"), Currency: "VES"}
	u3 := domain.UserProfile{ID: 3, Name: "Other", Balance: decimal.RequireFromString("1000.00"), Currency: "VES"}

	t.Run("SCN-QR-01, SCN-QR-02 & SCN-QR-03: create, get, validate, and single-use consume", func(t *testing.T) {
		env := newTestEnv(u1, u2, u3)

		createRec := doJSON(env.router, http.MethodPost, "/transactions/qr-intent", `{"recipientId":2,"amount":150,"ttlSeconds":300}`, "")
		require.Equal(t, http.StatusCreated, createRec.Code)
		var intent domain.QRIntentDTO
		require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &intent))
		assert.True(t, intent.SingleUse)
		assert.Equal(t, "VES", intent.Currency)
		require.NotNil(t, intent.Amount)
		assert.Equal(t, float64(150), *intent.Amount)

		// SCN-QR-01 get
		getRec := doJSON(env.router, http.MethodGet, "/transactions/qr-intent/"+intent.IntentID, "", "")
		assert.Equal(t, http.StatusOK, getRec.Code)

		// SCN-QR-03 mismatch recipient & amount do NOT consume QR
		badRecipient := doJSON(env.router, http.MethodPost, "/transactions/transfer", `{"fromUserId":1,"toUserId":3,"amount":150,"qrIntentId":"`+intent.IntentID+`"}`, "")
		assert.Equal(t, http.StatusBadRequest, badRecipient.Code)
		badAmount := doJSON(env.router, http.MethodPost, "/transactions/transfer", `{"fromUserId":1,"toUserId":2,"amount":200,"qrIntentId":"`+intent.IntentID+`"}`, "")
		assert.Equal(t, http.StatusBadRequest, badAmount.Code)
		assert.Equal(t, http.StatusOK, doJSON(env.router, http.MethodGet, "/transactions/qr-intent/"+intent.IntentID, "", "").Code)

		// SCN-QR-02 consume once
		okRec := doJSON(env.router, http.MethodPost, "/transactions/transfer", `{"fromUserId":1,"toUserId":2,"amount":150,"qrIntentId":"`+intent.IntentID+`"}`, "")
		assert.Equal(t, http.StatusOK, okRec.Code)
		assert.True(t, env.users.profiles[1].Balance.Equal(decimal.RequireFromString("850.00")))

		// Second use fails without debiting
		reuseRec := doJSON(env.router, http.MethodPost, "/transactions/transfer", `{"fromUserId":1,"toUserId":2,"amount":150,"qrIntentId":"`+intent.IntentID+`"}`, "")
		assert.Equal(t, http.StatusNotFound, reuseRec.Code)
		assert.True(t, env.users.profiles[1].Balance.Equal(decimal.RequireFromString("850.00")))
	})
}
