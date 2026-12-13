package postgres_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

func TestPurgeExpiredCredentialsRemovesOnlyStaleRows(t *testing.T) {
	db, owner, _, dsn := testDB(t)
	ctx := context.Background()
	s, err := db.Register(ctx, "cleanup@example.test", "synthetic-cleanup-password")
	if err != nil {
		t.Fatal(err)
	}
	_, err = owner.Exec(ctx, `INSERT INTO auth_sessions(user_id,token_hash,created_at,expires_at,revoked_at) VALUES
 ($1,decode(repeat('a1',32),'hex'),now()-interval '30 days',now()-interval '8 days',NULL),
 ($1,decode(repeat('a2',32),'hex'),now()-interval '30 days',now()+interval '1 day',now()-interval '8 days'),
 ($1,decode(repeat('a3',32),'hex'),now()-interval '30 days',now()-interval '6 days',NULL),
 ($1,decode(repeat('a4',32),'hex'),now()-interval '30 days',now()+interval '1 day',now()-interval '6 days')`, s.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = owner.Exec(ctx, `INSERT INTO auth_challenges(id,user_id,purpose,email,token_hash,created_at,expires_at,consumed_at,revoked_at) VALUES
 ('00000000-0000-4000-8000-0000000000c1',$1,'PASSWORD_RESET',$2,decode(repeat('c1',32),'hex'),now()-interval '30 days',now()-interval '8 days',now()-interval '29 days',NULL),
 ('00000000-0000-4000-8000-0000000000c2',$1,'PASSWORD_RESET',$2,decode(repeat('c2',32),'hex'),now()-interval '30 days',now()+interval '1 day',now()-interval '8 days',NULL),
 ('00000000-0000-4000-8000-0000000000c3',$1,'EMAIL_VERIFICATION',$2,decode(repeat('c3',32),'hex'),now()-interval '30 days',now()-interval '6 days',NULL,now()-interval '6 days')`,
		s.User.ID, "cleanup@example.test")
	if err != nil {
		t.Fatal(err)
	}
	_, err = owner.Exec(ctx, `INSERT INTO identity_outbox(user_id,challenge_id,expires_at,completed_at,outcome)
 VALUES ($1,'00000000-0000-4000-8000-0000000000c1',now()-interval '29 days',now()-interval '29 days','ACCEPTED')`, s.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	count := func(query string) int {
		t.Helper()
		var n int
		if err := owner.QueryRow(ctx, query, s.User.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	sessionsBefore := count(`SELECT count(*) FROM auth_sessions WHERE user_id=$1`)
	challengesBefore := count(`SELECT count(*) FROM auth_challenges WHERE user_id=$1`)

	// The runtime role cannot delete credentials outside the cleanup context,
	// nor rows that are not yet eligible inside it.
	app, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close(ctx)
	if tag, err := app.Exec(ctx, `DELETE FROM auth_sessions`); err != nil || tag.RowsAffected() != 0 {
		t.Fatal("credential delete escaped cleanup context", tag.RowsAffected(), err)
	}
	tx, err := app.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `SELECT set_config('app.credential_cleanup','on',true)`); err != nil {
		t.Fatal(err)
	}
	if tag, err := tx.Exec(ctx, `DELETE FROM auth_sessions WHERE token_hash IN (decode(repeat('a3',32),'hex'),decode(repeat('a4',32),'hex'))`); err != nil || tag.RowsAffected() != 0 {
		t.Fatal("cleanup context deleted recent sessions", tag.RowsAffected(), err)
	}
	if tag, err := tx.Exec(ctx, `UPDATE auth_sessions SET revoked_at=now() WHERE token_hash=decode(repeat('a4',32),'hex')`); err != nil || tag.RowsAffected() != 0 {
		t.Fatal("cleanup context exposed a recent session to update", tag.RowsAffected(), err)
	}
	if _, err = tx.Exec(ctx, `UPDATE auth_sessions SET expires_at=now()+interval '1 day' WHERE token_hash=decode(repeat('a1',32),'hex')`); err == nil {
		t.Fatal("cleanup lock policy allowed a dead session to be revived")
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	got, err := db.PurgeExpiredCredentials(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Sessions != 2 || got.Challenges != 2 {
		t.Fatal("unexpected cleanup counts", got)
	}
	if n := count(`SELECT count(*) FROM auth_sessions WHERE user_id=$1`); n != sessionsBefore-2 {
		t.Fatal("cleanup removed the wrong sessions", n, sessionsBefore)
	}
	if n := count(`SELECT count(*) FROM auth_sessions WHERE user_id=$1 AND token_hash IN (decode(repeat('a3',32),'hex'),decode(repeat('a4',32),'hex'))`); n != 2 {
		t.Fatal("recently ended sessions must stay for the grace window", n)
	}
	if n := count(`SELECT count(*) FROM auth_challenges WHERE user_id=$1`); n != challengesBefore-2 {
		t.Fatal("cleanup removed the wrong challenges", n, challengesBefore)
	}
	if n := count(`SELECT count(*) FROM auth_challenges WHERE user_id=$1 AND id='00000000-0000-4000-8000-0000000000c3'`); n != 1 {
		t.Fatal("recently revoked challenge removed", n)
	}
	if n := count(`SELECT count(*) FROM identity_outbox WHERE user_id=$1`); n != 0 {
		t.Fatal("outbox envelope survived its challenge", n)
	}
	if _, err = db.Authenticate(ctx, s.Token); err != nil {
		t.Fatal("cleanup removed the live session", err)
	}
	if got, err = db.PurgeExpiredCredentials(ctx); err != nil || got != (postgres.CredentialCleanup{}) {
		t.Fatal("repeat cleanup must be a no-op", got, err)
	}
}

func TestPurgeExpiredCredentialsIsBounded(t *testing.T) {
	db, owner, _, _ := testDB(t)
	ctx := context.Background()
	s, err := db.Register(ctx, "cleanup-bound@example.test", "synthetic-cleanup-password")
	if err != nil {
		t.Fatal(err)
	}
	total := postgres.CredentialCleanupBatch + 25
	_, err = owner.Exec(ctx, `INSERT INTO auth_sessions(user_id,token_hash,created_at,expires_at)
 SELECT $1,decode(lpad(to_hex(g),64,'0'),'hex'),now()-interval '30 days',now()-interval '10 days' FROM generate_series(1,$2::int) g`, s.User.ID, total)
	if err != nil {
		t.Fatal(err)
	}
	first, err := db.PurgeExpiredCredentials(ctx)
	if err != nil || first.Sessions != postgres.CredentialCleanupBatch {
		t.Fatal("first batch not bounded", first, err)
	}
	second, err := db.PurgeExpiredCredentials(ctx)
	if err != nil || second.Sessions != 25 {
		t.Fatal("second batch did not finish the backlog", second, err)
	}
}

func TestReadinessRequiresCredentialCleanupPolicies(t *testing.T) {
	db, owner, _, _ := testDB(t)
	ctx := context.Background()
	if err := db.Ready(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `DROP POLICY auth_challenges_cleanup_delete ON auth_challenges`); err != nil {
		t.Fatal(err)
	}
	if err := db.Ready(ctx); err == nil {
		t.Fatal("readiness accepted a missing cleanup policy")
	}
}
