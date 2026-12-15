package postgres_test

import (
	"context"
	"testing"
)

func TestAccountExportCarriesTVmazeNoticeOnlyForTVmazeNotifications(t *testing.T) {
	db, owner, _, _ := testDB(t)
	ctx := context.Background()
	const password = "synthetic-export-notice-password"
	first, err := db.Register(ctx, "notice-one@example.test", password)
	if err != nil {
		t.Fatal(err)
	}
	second, err := db.Register(ctx, "notice-two@example.test", password)
	if err != nil {
		t.Fatal(err)
	}
	var animeID string
	if err = owner.QueryRow(ctx, `INSERT INTO anime(canonical_title) VALUES('Synthetic Notice Title') RETURNING id::text`).Scan(&animeID); err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, `INSERT INTO domain_events(id,event_key,event_type,aggregate_type,aggregate_id,payload) VALUES
		('00000000-0000-4000-8000-0000000000a1','synthetic:tvmaze-schedule','SCHEDULE_CHANGED','ANIME',$1,'{"number":1,"track":"UNKNOWN","provider":"tvmaze"}'),
		('00000000-0000-4000-8000-0000000000a2','synthetic:primary-release','EPISODE_RELEASED','ANIME',$1,'{"number":1,"track":"SUB","provider":"synthetic"}')`, animeID)

	export, err := db.ExportAccount(ctx, first.Token)
	if err != nil || len(export.DataNotices) != 0 {
		t.Fatal("export without notifications carried a notice", err, export.DataNotices)
	}
	queueExec(t, owner, `INSERT INTO notifications(user_id,event_id,title,body) VALUES
		($1,'00000000-0000-4000-8000-0000000000a2','Synthetic release','Synthetic body'),
		($2,'00000000-0000-4000-8000-0000000000a1','Synthetic schedule','Synthetic body')`, first.User.ID, second.User.ID)
	if export, err = db.ExportAccount(ctx, first.Token); err != nil || len(export.DataNotices) != 0 {
		t.Fatal("non-TVmaze notification or another account's notice leaked a notice", err, export.DataNotices)
	}
	export, err = db.ExportAccount(ctx, second.Token)
	if err != nil || len(export.DataNotices) != 1 {
		t.Fatal("TVmaze-derived notification exported without a notice", err, export.DataNotices)
	}
	notice := export.DataNotices[0]
	if notice.Provider != "tvmaze" || notice.License != "CC BY-SA 4.0" ||
		notice.LicenseURL != "https://creativecommons.org/licenses/by-sa/4.0/" ||
		notice.SourceURL != "https://www.tvmaze.com/" || len(notice.AppliesTo) != 1 || notice.AppliesTo[0] != "notifications" {
		t.Fatalf("unexpected notice: %+v", notice)
	}
}
