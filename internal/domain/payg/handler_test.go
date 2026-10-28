package payg

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func paygTestContext(userID uint) context.Context {
	return identity.WithUser(
		context.Background(),
		identity.UserIdentity{
			UserID: userID,
		},
	)
}

func newPaygHandler(repo Repository) *Handler {
	service := NewService()
	service.repo = repo
	service.jobService = testJobsService()

	return NewHandler(service)
}

func TestHandler_CreatePayment_Unauthorized(t *testing.T) {
	handler := newPaygHandler(&mockPaygRepository{})

	req := httptest.NewRequest(
		http.MethodPost,
		"/payg/payment",
		bytes.NewBufferString(`{
			"job_id":25,
			"job_type":"domestic"
		}`),
	)

	rec := httptest.NewRecorder()

	handler.CreatePayment(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusUnauthorized,
			rec.Code,
		)
	}
}

func TestHandler_CreatePayment_InvalidJSON(t *testing.T) {
	handler := newPaygHandler(&mockPaygRepository{})

	req := httptest.NewRequest(
		http.MethodPost,
		"/payg/payment",
		bytes.NewBufferString(`{invalid`),
	)

	req = req.WithContext(paygTestContext(7))

	rec := httptest.NewRecorder()

	handler.CreatePayment(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusBadRequest,
			rec.Code,
		)
	}
}

func TestHandler_CreatePayment_InvalidInput(t *testing.T) {
	handler := newPaygHandler(&mockPaygRepository{})

	body := `{
		"job_id":0,
		"job_type":"domestic"
	}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/payg/payment",
		bytes.NewBufferString(body),
	)

	req = req.WithContext(paygTestContext(7))

	rec := httptest.NewRecorder()

	handler.CreatePayment(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusBadRequest,
			rec.Code,
		)
	}
}

func TestHandler_CreatePayment_UnsupportedJob(t *testing.T) {
	handler := newPaygHandler(&mockPaygRepository{})

	body := `{
		"job_id":25,
		"job_type":"gardening"
	}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/payg/payment",
		bytes.NewBufferString(body),
	)

	req = req.WithContext(paygTestContext(7))

	rec := httptest.NewRecorder()

	handler.CreatePayment(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusBadRequest,
			rec.Code,
		)
	}
}

func TestHandler_CreatePayment_Success(t *testing.T) {
	handler := newPaygHandler(&mockPaygRepository{})

	body := `{
		"job_id":25,
		"job_type":"domestic"
	}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/payg/payment",
		bytes.NewBufferString(body),
	)

	req = req.WithContext(paygTestContext(7))

	rec := httptest.NewRecorder()

	handler.CreatePayment(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusCreated,
			rec.Code,
			rec.Body.String(),
		)
	}

	var payment PostingPayment

	if err := json.Unmarshal(rec.Body.Bytes(), &payment); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if payment.JobID != 25 {
		t.Fatalf("expected job ID 25, got %d", payment.JobID)
	}

	if payment.UserID != 7 {
		t.Fatalf("expected user ID 7, got %d", payment.UserID)
	}

	if payment.AmountPence != 500 {
		t.Fatalf(
			"expected amount 500, got %d",
			payment.AmountPence,
		)
	}

	if payment.Status != PaymentStatusPending {
		t.Fatalf(
			"expected status %s, got %s",
			PaymentStatusPending,
			payment.Status,
		)
	}
}

func TestHandler_CreatePayment_RepositoryError(t *testing.T) {
	repoErr := errors.New("database failure")

	repo := &mockPaygRepository{
		createFunc: func(
			ctx context.Context,
			payment *PostingPayment,
		) error {
			return repoErr
		},
	}

	handler := newPaygHandler(repo)

	body := `{
		"job_id":25,
		"job_type":"domestic"
	}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/payg/payment",
		bytes.NewBufferString(body),
	)

	req = req.WithContext(paygTestContext(7))

	rec := httptest.NewRecorder()

	handler.CreatePayment(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusInternalServerError,
			rec.Code,
		)
	}
}

func TestHandler_GetPostingFee_Success(t *testing.T) {
	handler := newPaygHandler(&mockPaygRepository{})

	req := httptest.NewRequest(
		http.MethodGet,
		"/payg/fee?job_type=domestic",
		nil,
	)

	rec := httptest.NewRecorder()

	handler.GetPostingFee(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusOK,
			rec.Code,
		)
	}

	var fee Postingfee

	if err := json.Unmarshal(rec.Body.Bytes(), &fee); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if fee.AmountPence != 500 {
		t.Fatalf(
			"expected 500 pence, got %d",
			fee.AmountPence,
		)
	}

	if fee.Currency != "gbp" {
		t.Fatalf(
			"expected gbp, got %s",
			fee.Currency,
		)
	}
}

func TestHandler_GetPostingFee_UnsupportedJob(t *testing.T) {
	handler := newPaygHandler(&mockPaygRepository{})

	req := httptest.NewRequest(
		http.MethodGet,
		"/payg/fee?job_type=gardening",
		nil,
	)

	rec := httptest.NewRecorder()

	handler.GetPostingFee(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusBadRequest,
			rec.Code,
		)
	}
}
