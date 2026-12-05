package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

type CommandCentreReader interface {
	Overview(context.Context) (*CommandCentreOverview, error)
}

type CommandCentreHandler struct {
	reader CommandCentreReader
}

func NewCommandCentreHandler(
	reader CommandCentreReader,
) *CommandCentreHandler {
	return &CommandCentreHandler{reader: reader}
}

func (h *CommandCentreHandler) Overview(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")

	ctx, cancel := context.WithTimeout(
		r.Context(), 10*time.Second,
	)
	defer cancel()

	result, err := h.reader.Overview(ctx)
	if err != nil || result == nil {
		w.WriteHeader(http.StatusInternalServerError)

		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Unable to load admin command centre",
		})
		return
	}

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(result)
}
