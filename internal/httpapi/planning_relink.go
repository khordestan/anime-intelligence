package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

func relinkFirstPass(db *postgres.DB, watching bool) func(http.ResponseWriter, *http.Request, string, postgres.User) {
	relink := (*postgres.Repository).RelinkPlanning
	invalidCode, progressCode, changedCode := "invalid_planning_relink", "planning_destination_progress_incompatible", "planning_entry_changed"
	if watching {
		relink = (*postgres.Repository).RelinkWatching
		invalidCode, progressCode, changedCode = "invalid_watching_relink", "watching_destination_progress_incompatible", "watching_entry_changed"
	}
	return func(w http.ResponseWriter, r *http.Request, token string, user postgres.User) {
		if !user.EmailVerified {
			authError(w, http.StatusForbidden, "email_verification_required")
			return
		}
		var body struct {
			KeepProgress      bool      `json:"keepProgress"`
			KeepSeriesRating  bool      `json:"keepSeriesRating"`
			KeepNote          bool      `json:"keepNote"`
			TargetAnimeID     string    `json:"targetAnimeId"`
			ExpectedUpdatedAt time.Time `json:"expectedUpdatedAt"`
		}
		entryID := r.PathValue("id")
		if !validSessionID(entryID) || decodeAuth(w, r, &body) != nil || !validSessionID(body.TargetAnimeID) || body.ExpectedUpdatedAt.IsZero() {
			authError(w, http.StatusBadRequest, invalidCode)
			return
		}
		entry, found, err := relink(db.Repository(token), r.Context(), entryID, strings.ToLower(body.TargetAnimeID), body.ExpectedUpdatedAt, body.KeepNote, body.KeepProgress, body.KeepSeriesRating)
		switch {
		case errors.Is(err, postgres.ErrPlanningRelinkProgress):
			authError(w, http.StatusConflict, progressCode)
		case errors.Is(err, postgres.ErrPlanningRelinkConflict):
			authError(w, http.StatusConflict, changedCode)
		case errors.Is(err, postgres.ErrPlanningRelinkTarget):
			authError(w, http.StatusNotFound, "anime_not_found")
		case err != nil:
			rewatchError(w, err)
		case !found:
			authError(w, http.StatusNotFound, "tracker_not_found")
		default:
			writeJSON(w, http.StatusOK, entry)
		}
	}
}
