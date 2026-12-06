package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

func combineViewing(db *postgres.DB) func(http.ResponseWriter, *http.Request, string, postgres.User) {
	return func(w http.ResponseWriter, r *http.Request, token string, user postgres.User) {
		if !user.EmailVerified {
			authError(w, http.StatusForbidden, "email_verification_required")
			return
		}
		var body struct {
			TargetAnimeID        string    `json:"targetAnimeId"`
			ExpectedUpdatedAt    time.Time `json:"expectedUpdatedAt"`
			DestinationUpdatedAt time.Time `json:"destinationUpdatedAt"`
			RatingPreference     string    `json:"ratingPreference"`
		}
		id := r.PathValue("id")
		if !validSessionID(id) || decodeAuth(w, r, &body) != nil || !validSessionID(body.TargetAnimeID) ||
			body.ExpectedUpdatedAt.IsZero() || body.DestinationUpdatedAt.IsZero() ||
			(body.RatingPreference != "" && body.RatingPreference != "source" && body.RatingPreference != "destination") {
			authError(w, http.StatusBadRequest, "invalid_viewing_combination")
			return
		}
		entry, found, err := db.Repository(token).CombineViewing(r.Context(), strings.ToLower(id), strings.ToLower(body.TargetAnimeID), postgres.CombineViewingOptions{
			SourceUpdatedAt: body.ExpectedUpdatedAt, DestinationUpdatedAt: body.DestinationUpdatedAt, RatingPreference: body.RatingPreference,
		})
		switch {
		case errors.Is(err, postgres.ErrCombineRatings):
			authError(w, http.StatusConflict, "combine_ratings_incompatible")
		case errors.Is(err, postgres.ErrCombineNotes):
			authError(w, http.StatusConflict, "combine_notes_too_long")
		case errors.Is(err, postgres.ErrPlanningRelinkProgress):
			authError(w, http.StatusConflict, "combine_progress_incompatible")
		case errors.Is(err, postgres.ErrViewingRelinkSeason):
			authError(w, http.StatusConflict, "relink_season_rating_incompatible")
		case errors.Is(err, postgres.ErrPlanningRelinkConflict):
			authError(w, http.StatusConflict, "combine_entries_changed")
		case err != nil:
			rewatchError(w, err)
		case !found:
			authError(w, http.StatusNotFound, "tracker_not_found")
		default:
			writeJSON(w, http.StatusOK, entry)
		}
	}
}
