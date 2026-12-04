package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

func relinkViewing(db *postgres.DB, mode string) func(http.ResponseWriter, *http.Request, string, postgres.User) {
	relink := (*postgres.Repository).RelinkPlanning
	invalidCode, progressCode, changedCode := "invalid_planning_relink", "planning_destination_progress_incompatible", "planning_entry_changed"
	switch mode {
	case "watching":
		relink = (*postgres.Repository).RelinkWatching
		invalidCode, progressCode, changedCode = "invalid_watching_relink", "watching_destination_progress_incompatible", "watching_entry_changed"
	case "completed":
		relink = (*postgres.Repository).RelinkCompleted
		invalidCode, progressCode, changedCode = "invalid_completed_relink", "completed_destination_progress_incompatible", "completed_entry_changed"
	case "on-hold":
		relink = (*postgres.Repository).RelinkOnHold
		invalidCode, progressCode, changedCode = "invalid_on_hold_relink", "on_hold_destination_progress_incompatible", "on_hold_entry_changed"
	case "dropped":
		relink = (*postgres.Repository).RelinkDropped
		invalidCode, progressCode, changedCode = "invalid_dropped_relink", "dropped_destination_progress_incompatible", "dropped_entry_changed"
	case "rewatch":
		relink = (*postgres.Repository).RelinkRewatch
		invalidCode, progressCode, changedCode = "invalid_rewatch_relink", "rewatch_destination_progress_incompatible", "rewatch_entry_changed"
	}
	return func(w http.ResponseWriter, r *http.Request, token string, user postgres.User) {
		if !user.EmailVerified {
			authError(w, http.StatusForbidden, "email_verification_required")
			return
		}
		var body struct {
			ReplacePlanningUpdatedAt *time.Time `json:"replacePlanningUpdatedAt"`
			KeepHistory              bool       `json:"keepHistory"`
			KeepProgress             bool       `json:"keepProgress"`
			KeepSeasonRating         bool       `json:"keepSeasonRating"`
			KeepSeriesRating         bool       `json:"keepSeriesRating"`
			KeepNote                 bool       `json:"keepNote"`
			TargetAnimeID            string     `json:"targetAnimeId"`
			ExpectedUpdatedAt        time.Time  `json:"expectedUpdatedAt"`
		}
		entryID := r.PathValue("id")
		if !validSessionID(entryID) || decodeAuth(w, r, &body) != nil || !validSessionID(body.TargetAnimeID) || body.ExpectedUpdatedAt.IsZero() ||
			(body.ReplacePlanningUpdatedAt != nil && body.ReplacePlanningUpdatedAt.IsZero()) || (mode == "rewatch" && !body.KeepHistory) {
			authError(w, http.StatusBadRequest, invalidCode)
			return
		}
		entry, found, err := relink(db.Repository(token), r.Context(), entryID, strings.ToLower(body.TargetAnimeID), body.ExpectedUpdatedAt, postgres.ViewingRelinkOptions{
			ReplacePlanningUpdatedAt: body.ReplacePlanningUpdatedAt, KeepHistory: body.KeepHistory, KeepNote: body.KeepNote, KeepProgress: body.KeepProgress,
			KeepSeriesRating: body.KeepSeriesRating, KeepSeasonRating: body.KeepSeasonRating,
		})
		switch {
		case errors.Is(err, postgres.ErrViewingRelinkSeason):
			authError(w, http.StatusConflict, "relink_season_rating_incompatible")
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
