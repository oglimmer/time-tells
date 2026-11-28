package timeline

import (
	"context"
	"os"
	"testing"

	"time-tells/backend/internal/db"
)

// TestDeleteOwnerDB checks account deletion removes only that owner's rows; set TT_TEST_DATABASE_URL to enable.
func TestDeleteOwnerDB(t *testing.T) {
	dsn := os.Getenv("TT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TT_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s := &Store{DB: pool}
	defer s.DeleteOwner(ctx, "del-test-keep")

	for _, owner := range []string{"del-test-gone", "del-test-keep"} {
		tl, err := s.Create(ctx, owner, TimelineInput{Title: "t", Slug: owner})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.CreateEvent(ctx, owner, tl.ID, EventInput{Title: "e", EventDate: "2000-01-01", DatePrecision: "day"}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SaveImage(ctx, owner, "image/png", []byte{1}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DeleteOwner(ctx, "del-test-gone"); err != nil {
		t.Fatal(err)
	}
	count := func(owner string) (n int) {
		err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM timelines WHERE owner_sub = $1)
			+ (SELECT count(*) FROM images WHERE owner_sub = $1)
			+ (SELECT count(*) FROM events e JOIN timelines t ON t.id = e.timeline_id WHERE t.owner_sub = $1)`, owner).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count("del-test-gone"); n != 0 {
		t.Errorf("deleted owner still has %d rows", n)
	}
	if n := count("del-test-keep"); n != 3 {
		t.Errorf("other owner has %d rows, want 3", n)
	}
	var orphans int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM events e WHERE NOT EXISTS (SELECT 1 FROM timelines t WHERE t.id = e.timeline_id)`).Scan(&orphans)
	if orphans != 0 {
		t.Errorf("%d orphan events", orphans)
	}
}
