package reputation

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
)

func RegisterCompanyLeaderboardRoutes(
	r chi.Router,
	db *sql.DB, guards ...func(http.Handler) http.Handler) {
	service := NewCompanyLeaderboardService(
		NewSQLCompanyLeaderboardRepository(db),
	).WithCredentialRepository(
		NewSQLCredentialRepository(db),
	)

	registerTeamLeaderboardRoutes(r.With(guards...), service)
}

func registerTeamLeaderboardRoutes(
	r chi.Router,
	service *CompanyLeaderboardService,
) {
	r.Get(
		"/reputation/leaderboard/companies",
		func(w http.ResponseWriter, req *http.Request) {
			limit := 50
			offset := 0

			if raw := req.URL.Query().Get("limit"); raw != "" {
				n, err := strconv.Atoi(raw)
				if err != nil || n < 0 {
					http.Error(
						w,
						"invalid limit",
						http.StatusBadRequest,
					)
					return
				}

				limit = n
			}

			if raw := req.URL.Query().Get("offset"); raw != "" {
				n, err := strconv.Atoi(raw)
				if err != nil || n < 0 {
					http.Error(
						w,
						"invalid offset",
						http.StatusBadRequest,
					)
					return
				}

				offset = n
			}

			result, err := service.List(
				req.Context(),
				limit,
				offset,
			)

			if err != nil {
				log.Printf(
					"company leaderboard database error: %v",
					err,
				)

				http.Error(
					w,
					"internal server error",
					http.StatusInternalServerError,
				)
				return
			}

			w.Header().Set(
				"Content-Type",
				"application/json",
			)

			_ = json.NewEncoder(w).Encode(result)
		},
	)

	r.Get(
		"/reputation/leaderboard/duo",
		func(w http.ResponseWriter, req *http.Request) {
			limit := 50
			offset := 0

			if raw := req.URL.Query().Get("limit"); raw != "" {
				n, err := strconv.Atoi(raw)
				if err != nil || n < 0 {
					http.Error(w, "invalid limit", http.StatusBadRequest)
					return
				}
				limit = n
			}

			if raw := req.URL.Query().Get("offset"); raw != "" {
				n, err := strconv.Atoi(raw)
				if err != nil || n < 0 {
					http.Error(w, "invalid offset", http.StatusBadRequest)
					return
				}
				offset = n
			}

			result, err := service.ListTeam(
				req.Context(),
				"duo",
				limit,
				offset,
			)
			if err != nil {
				log.Printf("duo leaderboard database error: %v", err)
				http.Error(w, "internal server error", http.StatusInternalServerError)
				return
			}

			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(result)
		},
	)

	r.Get(
		"/reputation/leaderboard/small-teams",
		func(w http.ResponseWriter, req *http.Request) {
			limit := 50
			offset := 0

			if raw := req.URL.Query().Get("limit"); raw != "" {
				n, err := strconv.Atoi(raw)
				if err != nil || n < 0 {
					http.Error(w, "invalid limit", http.StatusBadRequest)
					return
				}
				limit = n
			}

			if raw := req.URL.Query().Get("offset"); raw != "" {
				n, err := strconv.Atoi(raw)
				if err != nil || n < 0 {
					http.Error(w, "invalid offset", http.StatusBadRequest)
					return
				}
				offset = n
			}

			result, err := service.ListTeam(
				req.Context(),
				"small_team",
				limit,
				offset,
			)
			if err != nil {
				log.Printf("small team leaderboard database error: %v", err)
				http.Error(w, "internal server error", http.StatusInternalServerError)
				return
			}

			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(result)
		},
	)

}
