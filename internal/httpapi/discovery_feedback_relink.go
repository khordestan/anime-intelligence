package httpapi

import (
	"net/http"
	"time"

	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

func relinkDiscoveryFeedback(db *postgres.DB) func(http.ResponseWriter, *http.Request, string, postgres.User) {
	return func(w http.ResponseWriter, r *http.Request, token string, _ postgres.User) {
		source := r.PathValue("id")
		var body struct {
			TargetAnimeID                   string     `json:"targetAnimeId"`
			Direction                       int        `json:"direction"`
			ExpectedUpdatedAt               time.Time  `json:"expectedUpdatedAt"`
			ExpectedMatchingTargetUpdatedAt *time.Time `json:"expectedMatchingTargetUpdatedAt"`
			ExpectedOpposingTargetUpdatedAt *time.Time `json:"expectedOpposingTargetUpdatedAt"`
		}
		if !validSessionID(source) || decodeAuth(w, r, &body) != nil || !validSessionID(body.TargetAnimeID) ||
			(body.Direction != -1 && body.Direction != 1) || body.ExpectedUpdatedAt.IsZero() ||
			(body.ExpectedMatchingTargetUpdatedAt != nil && body.ExpectedMatchingTargetUpdatedAt.IsZero()) ||
			(body.ExpectedOpposingTargetUpdatedAt != nil && (body.ExpectedOpposingTargetUpdatedAt.IsZero() || body.ExpectedMatchingTargetUpdatedAt != nil)) {
			authError(w, http.StatusBadRequest, "invalid_feedback_relink")
			return
		}
		targetTimestamp, targetDirection := body.ExpectedMatchingTargetUpdatedAt, body.Direction
		if body.ExpectedOpposingTargetUpdatedAt != nil {
			targetTimestamp, targetDirection = body.ExpectedOpposingTargetUpdatedAt, -body.Direction
		}
		moved, err := db.Repository(token).RelinkDiscoveryTitleFeedback(r.Context(), source, body.TargetAnimeID, body.Direction, body.ExpectedUpdatedAt, targetTimestamp, targetDirection)
		if err != nil {
			matchError(w, err)
			return
		}
		if !moved {
			authError(w, http.StatusConflict, "feedback_relink_conflict")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
