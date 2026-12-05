package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

type reviewedFollowSettings struct {
	CreatedAt       time.Time `json:"createdAt"`
	Track           string    `json:"track"`
	Scope           string    `json:"scope"`
	ScheduleNotices *bool     `json:"scheduleNotices"`
}

func registerFollowRelinkRoute(mux *http.ServeMux, db *postgres.DB, protect func(func(http.ResponseWriter, *http.Request, string, postgres.User)) http.HandlerFunc) {
	mux.HandleFunc("POST /api/v1/follows/{id}/relink", protect(func(w http.ResponseWriter, r *http.Request, token string, _ postgres.User) {
		source := r.PathValue("id")
		var body struct {
			ReviewSelectedScopes     bool                    `json:"reviewSelectedScopes"`
			KeepDestination          *reviewedFollowSettings `json:"keepDestination"`
			KeepDestinationCreatedAt *time.Time              `json:"keepDestinationCreatedAt"`
			TargetAnimeID            string                  `json:"targetAnimeId"`
			ExpectedCreated          time.Time               `json:"expectedCreatedAt"`
			Track                    string                  `json:"track"`
			Scope                    string                  `json:"scope"`
			ScheduleNotices          *bool                   `json:"scheduleNotices"`
		}
		if decodeAuth(w, r, &body) != nil {
			authError(w, http.StatusBadRequest, "invalid_json")
			return
		}
		if !validSessionID(source) || !validSessionID(body.TargetAnimeID) || body.ExpectedCreated.IsZero() ||
			(body.KeepDestinationCreatedAt != nil && body.KeepDestinationCreatedAt.IsZero()) ||
			body.Track == "" || body.Scope == "" || body.ScheduleNotices == nil {
			authError(w, http.StatusBadRequest, "invalid_follow_relink")
			return
		}
		expected := postgres.Follow{Track: body.Track, Scope: body.Scope, ScheduleNotices: *body.ScheduleNotices, CreatedAt: body.ExpectedCreated}
		var destination *postgres.Follow
		if body.KeepDestination != nil {
			review := body.KeepDestination
			if body.KeepDestinationCreatedAt != nil || review.CreatedAt.IsZero() || review.Track == "" || review.Scope == "" || review.ScheduleNotices == nil {
				authError(w, http.StatusBadRequest, "invalid_follow_relink")
				return
			}
			destination = &postgres.Follow{Track: review.Track, Scope: review.Scope, ScheduleNotices: *review.ScheduleNotices, CreatedAt: review.CreatedAt}
		} else if body.KeepDestinationCreatedAt != nil {
			matching := expected
			matching.CreatedAt = *body.KeepDestinationCreatedAt
			destination = &matching
		}
		found, err := db.Repository(token).RelinkFollow(r.Context(), source, body.TargetAnimeID, expected, destination, body.ReviewSelectedScopes)
		switch {
		case errors.Is(err, postgres.ErrFollowRelinkConflict):
			authError(w, http.StatusConflict, "follow_relink_conflict")
		case err != nil:
			releaseError(w, err)
		case !found:
			authError(w, http.StatusNotFound, "anime_not_found")
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
}
