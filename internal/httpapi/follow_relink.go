package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

func registerFollowRelinkRoute(mux *http.ServeMux, db *postgres.DB, protect func(func(http.ResponseWriter, *http.Request, string, postgres.User)) http.HandlerFunc) {
	mux.HandleFunc("POST /api/v1/follows/{id}/relink", protect(func(w http.ResponseWriter, r *http.Request, token string, _ postgres.User) {
		source := r.PathValue("id")
		var body struct {
			KeepDestinationCreatedAt *time.Time `json:"keepDestinationCreatedAt"`
			TargetAnimeID            string     `json:"targetAnimeId"`
			ExpectedCreated          time.Time  `json:"expectedCreatedAt"`
			Track                    string     `json:"track"`
			Scope                    string     `json:"scope"`
			ScheduleNotices          *bool      `json:"scheduleNotices"`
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
		found, err := db.Repository(token).RelinkFollow(r.Context(), source, body.TargetAnimeID, expected, body.KeepDestinationCreatedAt)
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
