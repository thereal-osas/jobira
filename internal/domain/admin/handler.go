package admin

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	jobsdomain "github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/rodrigueghenda/jobira/internal/domain/profilemedia"
	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
	usersdomain "github.com/rodrigueghenda/jobira/internal/domain/users"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type Handler struct {
	service *Service
}

type DashboardMessage struct {
	Message string `json:"message"`
}

type moderateMediaRequest struct {
	Reason string `json:"reason"`
}

func NewHandler(service *Service) *Handler {
	return &Handler{
		service: service,
	}
}

func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	response.JSON(w, http.StatusOK, DashboardMessage{
		Message: h.service.DashboardMessage(),
	})
}

func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	filters, err := parseAdminUserFilters(r)
	if err != nil {
		response.Error(
			w,
			http.StatusBadRequest,
			err.Error(),
		)
		return
	}

	result, err := h.service.ListUsers(
		r.Context(),
		filters,
	)
	if err != nil {
		switch {
		case errors.Is(err, usersdomain.ErrInvalidInput):
			response.Error(
				w,
				http.StatusBadRequest,
				err.Error(),
			)

		default:
			response.Error(
				w,
				http.StatusInternalServerError,
				err.Error(),
			)
		}

		return
	}

	response.JSON(
		w,
		http.StatusOK,
		result,
	)
}
func (h *Handler) ReputationLeaderboard(
	w http.ResponseWriter,
	r *http.Request,
) {
	filters, err := parseLeaderboardFilters(r)
	if err != nil {
		response.Error(
			w,
			http.StatusBadRequest,
			err.Error(),
		)
		return
	}

	leaderboard, err := h.service.ReputationLeaderboard(
		r.Context(),
		filters,
	)
	if err != nil {
		response.Error(
			w,
			http.StatusInternalServerError,
			err.Error(),
		)
		return
	}

	response.JSON(
		w,
		http.StatusOK,
		leaderboard,
	)
}

func (h *Handler) SuspendUser(
	w http.ResponseWriter,
	r *http.Request,
) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(
			w,
			http.StatusUnauthorized,
			"unauthorized",
		)
		return
	}

	userID, err := parseUserID(r)
	if err != nil {
		response.Error(
			w,
			http.StatusBadRequest,
			"invalid user id",
		)
		return
	}

	var req SuspendUserRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(
			w,
			http.StatusBadRequest,
			"invalid request body",
		)
		return
	}

	user, err := h.service.SuspendUser(
		r.Context(),
		userID,
		currentUser.UserID,
		req.Reason,
	)
	if err != nil {
		switch {
		case errors.Is(err, usersdomain.ErrInvalidInput),
			errors.Is(err, usersdomain.ErrSuspensionReasonRequired):
			response.Error(
				w,
				http.StatusBadRequest,
				err.Error(),
			)

		case errors.Is(err, usersdomain.ErrUserNotFound):
			response.Error(
				w,
				http.StatusNotFound,
				err.Error(),
			)

		case errors.Is(err, usersdomain.ErrCannotSuspendSelf),
			errors.Is(err, usersdomain.ErrUserAlreadySuspended):
			response.Error(
				w,
				http.StatusConflict,
				err.Error(),
			)

		default:
			response.Error(
				w,
				http.StatusInternalServerError,
				err.Error(),
			)
		}

		return
	}

	response.JSON(
		w,
		http.StatusOK,
		user,
	)
}

func (h *Handler) ReactivateUser(
	w http.ResponseWriter,
	r *http.Request,
) {
	userID, err := parseUserID(r)
	if err != nil {
		response.Error(
			w,
			http.StatusBadRequest,
			"invalid user id",
		)
		return
	}

	currentUser, identityErr := identity.FromContext(r.Context())
	if identityErr != nil || currentUser.UserID == 0 {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	user, err := h.service.ReactivateUser(
		r.Context(),
		userID, currentUser.UserID,
	)
	if err != nil {
		switch {
		case errors.Is(err, usersdomain.ErrInvalidInput):
			response.Error(
				w,
				http.StatusBadRequest,
				err.Error(),
			)

		case errors.Is(err, usersdomain.ErrUserNotFound):
			response.Error(
				w,
				http.StatusNotFound,
				err.Error(),
			)

		case errors.Is(err, usersdomain.ErrUserAlreadyActive):
			response.Error(
				w,
				http.StatusConflict,
				err.Error(),
			)

		default:
			response.Error(
				w,
				http.StatusInternalServerError,
				err.Error(),
			)
		}

		return
	}

	response.JSON(
		w,
		http.StatusOK,
		user,
	)
}

func (h *Handler) ListJobs(w http.ResponseWriter, r *http.Request) {
	filters, err := parseAdminJobFilters(r)
	if err != nil {
		response.Error(
			w,
			http.StatusBadRequest,
			err.Error(),
		)
		return
	}

	result, err := h.service.ListJobs(
		r.Context(),
		filters,
	)
	if err != nil {
		switch {
		case errors.Is(err, jobsdomain.ErrInvalidInput):
			response.Error(
				w,
				http.StatusBadRequest,
				err.Error(),
			)

		default:
			response.Error(
				w,
				http.StatusInternalServerError,
				"failed to list jobs",
			)
		}

		return
	}

	response.JSON(
		w,
		http.StatusOK,
		result,
	)
}

func (h *Handler) ApprovedMedia(w http.ResponseWriter, r *http.Request) {
	h.moderateMedia(w, r, profilemedia.ModerationApproved)
}

func (h *Handler) RejectMedia(w http.ResponseWriter, r *http.Request) {
	h.moderateMedia(w, r, profilemedia.ModerationRejected)
}

func (h *Handler) moderateMedia(w http.ResponseWriter, r *http.Request, status profilemedia.ModerationStatus,
) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil || currentUser.UserID == 0 {
		response.Error(w, http.StatusUnauthorized, "unautorized")
		return
	}

	mediaID, err := strconv.ParseUint(
		chi.URLParam(r, "mediaID"), 10, 64,
	)
	if err != nil || mediaID == 0 {
		response.Error(w, http.StatusBadRequest, "invalid media id")
		return
	}

	var req moderateMediaRequest

	if r.Body != nil {
		err = json.NewDecoder(r.Body).Decode(&req)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "invalid request body")
			return
		}
	}

	req.Reason = strings.TrimSpace(req.Reason)

	if status == profilemedia.ModerationRejected && req.Reason == "" {
		response.Error(w, http.StatusBadRequest, "rejection reason required")
		return
	}

	err = h.service.ModerateMedia(
		r.Context(),
		uint(mediaID),
		currentUser.UserID,
		status,
		req.Reason,
	)
	if err != nil {
		switch {
		case errors.Is(err, profilemedia.ErrInvalidInput),
			errors.Is(err, profilemedia.ErrInvalidModerationDecision):
			response.Error(w, http.StatusBadRequest, err.Error())

		case errors.Is(err, profilemedia.ErrMediaNotFound):
			response.Error(w, http.StatusNotFound, "media not found")

		default:
			response.Error(w, http.StatusInternalServerError, "failed to moderate media")
		}
		return
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"media_id": mediaID,
		"status":   status,
		"message":  "media moderation completed",
	})
}

func parseAdminJobFilters(
	r *http.Request,
) (jobsdomain.AdminJobFilters, error) {
	query := r.URL.Query()

	filters := jobsdomain.AdminJobFilters{
		Search:      query.Get("search"),
		Status:      query.Get("status"),
		JobType:     query.Get("job_type"),
		ListingType: query.Get("listing_type"),
	}

	if rawClientID := query.Get("client_id"); rawClientID != "" {
		clientID, err := strconv.ParseUint(
			rawClientID,
			10,
			64,
		)
		if err != nil || clientID == 0 {
			return jobsdomain.AdminJobFilters{},
				errors.New("invalid client id")
		}

		filters.ClientID = uint(clientID)
	}

	if rawLimit := query.Get("limit"); rawLimit != "" {
		limit, err := strconv.Atoi(rawLimit)
		if err != nil {
			return jobsdomain.AdminJobFilters{},
				errors.New("invalid limit value")
		}

		filters.Limit = limit
	}

	if rawOffset := query.Get("offset"); rawOffset != "" {
		offset, err := strconv.Atoi(rawOffset)
		if err != nil {
			return jobsdomain.AdminJobFilters{},
				errors.New("invalid offset value")
		}

		filters.Offset = offset
	}

	return filters, nil
}

func parseUserID(r *http.Request) (uint, error) {
	rawID := chi.URLParam(r, "userID")

	parsedID, err := strconv.ParseUint(
		rawID,
		10,
		64,
	)
	if err != nil || parsedID == 0 {
		return 0, errors.New("invalid user id")
	}

	return uint(parsedID), nil
}

func parseLeaderboardFilters(
	r *http.Request,
) (reputationdomain.LeaderboardFilters, error) {
	query := r.URL.Query()

	filters := reputationdomain.LeaderboardFilters{
		Search:    query.Get("search"),
		Location:  query.Get("location"),
		SortBy:    query.Get("sort_by"),
		SortOrder: query.Get("sort_order"),
	}

	if rawVerified := query.Get("verified"); rawVerified != "" {
		verified, err := strconv.ParseBool(rawVerified)
		if err != nil {
			return reputationdomain.LeaderboardFilters{},
				&leaderboardFilterError{
					message: "invalid verified value",
				}
		}

		filters.Verified = &verified
	}

	if rawLimit := query.Get("limit"); rawLimit != "" {
		limit, err := strconv.Atoi(rawLimit)
		if err != nil {
			return reputationdomain.LeaderboardFilters{},
				&leaderboardFilterError{
					message: "invalid limit value",
				}
		}

		filters.Limit = limit
	}

	if rawOffset := query.Get("offset"); rawOffset != "" {
		offset, err := strconv.Atoi(rawOffset)
		if err != nil {
			return reputationdomain.LeaderboardFilters{},
				&leaderboardFilterError{
					message: "invalid offset value",
				}
		}

		filters.Offset = offset
	}

	return filters, nil
}

func parseAdminUserFilters(r *http.Request) (usersdomain.AdminUserFilters, error) {
	query := r.URL.Query()

	filters := usersdomain.AdminUserFilters{
		Search:        query.Get("search"),
		Role:          query.Get("role"),
		AccountStatus: query.Get("account_status"),
	}

	if rawLimit := query.Get("limit"); rawLimit != "" {
		limit, err := strconv.Atoi(rawLimit)
		if err != nil {
			return usersdomain.AdminUserFilters{},
				errors.New("invalid limit value")
		}

		filters.Limit = limit
	}

	if rawOffset := query.Get("offset"); rawOffset != "" {
		offset, err := strconv.Atoi(rawOffset)
		if err != nil {
			return usersdomain.AdminUserFilters{},
				errors.New("invalid offset value")
		}

		filters.Offset = offset
	}

	return filters, nil
}

type leaderboardFilterError struct {
	message string
}

func (e *leaderboardFilterError) Error() string {
	return e.message
}
