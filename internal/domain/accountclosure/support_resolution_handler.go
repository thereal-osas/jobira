package accountclosure

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type SupportSubscriptionResolver interface {
	ResolveByAdmin(
		context.Context, uint, string, uint, string,
	) (SubscriptionCancellationEvidence, error)
}

type SupportResolutionHandler struct {
	resolver SupportSubscriptionResolver
}

func NewSupportResolutionHandler(
	resolver SupportSubscriptionResolver,
) *SupportResolutionHandler {
	return &SupportResolutionHandler{resolver: resolver}
}

func (h *SupportResolutionHandler) ResolveSubscription(
	w http.ResponseWriter, r *http.Request,
) {
	actor, err := identity.FromContext(r.Context())

	if err != nil || actor.UserID == 0 {
		response.Error(w, 401, "unauthorized")
		return
	}

	if actor.Role != "admin" {
		response.Error(w, 403, "forbidden")
		return
	}

	target, err := strconv.ParseUint(
		chi.URLParam(r, "userID"), 10, strconv.IntSize,
	)

	if err != nil || target == 0 {
		response.Error(w, 400, "invalid account ID")
		return
	}

	if uint(target) == actor.UserID {
		response.Error(w, 403, "forbidden")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 16384)

	var input struct {
		SubscriptionID string `json:"subscription_id"`
		Reason         string `json:"reason"`
	}

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&input); err != nil {
		response.Error(w, 400, "invalid request")
		return
	}

	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		response.Error(w, 400, "invalid request")
		return
	}

	reason := strings.TrimSpace(input.Reason)
	subscriptionID := input.SubscriptionID

	if reason == "" ||
		utf8.RuneCountInString(reason) > 2000 ||
		!strings.HasPrefix(subscriptionID, "sub_") ||
		len(subscriptionID) <= 4 ||
		len(subscriptionID) > 255 ||
		strings.TrimSpace(subscriptionID) != subscriptionID {
		response.Error(w, 400, "invalid resolution request")
		return
	}

	if h == nil || h.resolver == nil {
		response.Error(w, 503, "resolution unavailable")
		return
	}

	evidence, err := h.resolver.ResolveByAdmin(
		r.Context(),
		uint(target),
		subscriptionID,
		actor.UserID,
		reason,
	)

	if err != nil {
		switch {
		case errors.Is(err, ErrClosureSupportForbidden):
			response.Error(w, 403, "forbidden")
		case errors.Is(err, ErrInvalidSubscription):
			response.Error(w, 404, "subscription unavailable")
		case errors.Is(err, ErrResolutionBusy):
			response.Error(w, 409, "resolution already in progress")
		case errors.Is(err, ErrResolutionUnavailable):
			response.Error(w, 503, "resolution unavailable")
		default:
			response.Error(w, 502, "subscription resolution failed")
		}
		return
	}

	response.JSON(w, 200, struct {
		SubscriptionID    string `json:"subscription_id"`
		ProviderStatus    string `json:"provider_status"`
		CancelAtPeriodEnd bool   `json:"cancel_at_period_end"`
		CancelAt          int64  `json:"cancel_at"`
	}{
		SubscriptionID:    evidence.SubscriptionID,
		ProviderStatus:    evidence.Status,
		CancelAtPeriodEnd: evidence.CancelAtPeriodEnd,
		CancelAt:          evidence.CancelAt,
	})
}

func RegisterSupportResolutionRoutes(
	r chi.Router,
	handler *SupportResolutionHandler,
	authMiddleware func(http.Handler) http.Handler,
	adminMiddleware func(http.Handler) http.Handler,
) {
	r.With(authMiddleware, adminMiddleware).Post(
		"/admin/users/{userID}/closure/subscriptions/resolve",
		handler.ResolveSubscription,
	)
}
