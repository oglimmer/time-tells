package timeline

import (
	"bytes"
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
		tl, err := s.Create(ctx, owner, "", TimelineInput{Title: "t", Slug: owner})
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

// TestHiddenDB checks a hidden timeline leaves the public list but stays reachable by slug and owner list.
func TestHiddenDB(t *testing.T) {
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
	const owner = "hidden-test"
	defer s.DeleteOwner(ctx, owner)

	tl, err := s.Create(ctx, owner, "Ada", TimelineInput{Title: "t", Slug: owner})
	if err != nil || !tl.Public || tl.OwnerName != "Ada" {
		t.Fatalf("create: %+v %v", tl, err)
	}
	listed := func(o string) bool {
		list, err := s.List(ctx, o)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range list {
			if x.ID == tl.ID {
				return true
			}
		}
		return false
	}
	off := false
	if tl, err = s.Update(ctx, owner, "", tl.ID, TimelineInput{Title: "t", Slug: owner, Public: &off}); err != nil || tl.Public || tl.OwnerName != "Ada" {
		t.Fatalf("hide: %+v %v", tl, err)
	}
	if listed("") || !listed(owner) {
		t.Error("hidden timeline: want absent from public list, present in owner list")
	}
	if _, err := s.GetBySlug(ctx, owner); err != nil {
		t.Errorf("hidden timeline not reachable by slug: %v", err)
	}
	// nil Public keeps the current value
	if tl, err = s.Update(ctx, owner, "Ada L", tl.ID, TimelineInput{Title: "t", Slug: owner}); err != nil || tl.Public || tl.OwnerName != "Ada L" {
		t.Fatalf("update keeps hidden: %+v %v", tl, err)
	}
}

// TestEventTouchDB checks every event write bumps the timeline's updated_at and keeps owner scoping.
func TestEventTouchDB(t *testing.T) {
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
	const owner = "touch-test"
	defer s.DeleteOwner(ctx, owner)
	tl, err := s.Create(ctx, owner, "", TimelineInput{Title: "t", Slug: owner})
	if err != nil {
		t.Fatal(err)
	}
	last := tl.UpdatedAt
	bumped := func(step string) {
		t.Helper()
		d, err := s.GetOwned(ctx, owner, tl.ID)
		if err != nil || !d.UpdatedAt.After(last) {
			t.Fatalf("%s: updated_at %v not after %v (%v)", step, d.UpdatedAt, last, err)
		}
		last = d.UpdatedAt
	}
	in := EventInput{Title: "e", EventDate: "2000-01-01", DatePrecision: "day"}
	e, err := s.CreateEvent(ctx, owner, tl.ID, in)
	if err != nil || e.TimelineID != tl.ID {
		t.Fatalf("create: %+v %v", e, err)
	}
	bumped("create")
	in.Title = "e2"
	in.Licenses = []License{{Type: "image", Text: "CC BY 4.0", URL: "https://creativecommons.org/licenses/by/4.0/"}}
	if e, err = s.UpdateEvent(ctx, owner, e.ID, in); err != nil || e.Title != "e2" || len(e.Licenses) != 1 || e.Licenses[0] != in.Licenses[0] {
		t.Fatalf("update: %+v %v", e, err)
	}
	bumped("update")
	in.Translations = map[string]EventText{"de": {Title: "Ereignis"}}
	if e, err = s.UpdateEvent(ctx, owner, e.ID, in); err != nil || e.Translations["de"].Title != "Ereignis" {
		t.Fatalf("update translations: %+v %v", e.Translations, err)
	}
	tr := TimelineInput{Title: "t", Slug: owner, Lang: "en", DefaultLang: "de", Translations: map[string]TimelineText{"de": {Title: "Zeit"}}}
	if tl2, err := s.Update(ctx, owner, "", tl.ID, tr); err != nil || tl2.DefaultLang != "de" || tl2.Translations["de"].Title != "Zeit" {
		t.Fatalf("timeline translations: %+v %v", tl2, err)
	}
	bumped("translations")
	if _, err := s.UpdateEvent(ctx, "someone-else", e.ID, in); err != ErrNotFound {
		t.Errorf("foreign update: %v", err)
	}
	if err := s.DeleteEvent(ctx, "someone-else", e.ID); err != ErrNotFound {
		t.Errorf("foreign delete: %v", err)
	}
	if err := s.DeleteEvent(ctx, owner, e.ID); err != nil {
		t.Fatal(err)
	}
	bumped("delete")
	if err := s.DeleteEvent(ctx, owner, e.ID); err != ErrNotFound {
		t.Errorf("second delete: %v", err)
	}
}

// TestCleanOldDB checks that images stored before cleaning get their metadata removed once.
func TestCleanOldDB(t *testing.T) {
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
	const owner = "clean-old-test"
	defer s.DeleteOwner(ctx, owner)
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO images (owner_sub, content_type, data) VALUES ($1, 'image/jpeg', $2) RETURNING id::text`,
		owner, withExif(t, encodeJPEG(t, 40, 20), 6)).Scan(&id); err != nil {
		t.Fatal(err)
	}
	s.CleanOld(ctx)
	ct, data, err := s.Image(ctx, id)
	if err != nil || ct != "image/jpeg" || bytes.Contains(data, []byte("GPS-")) {
		t.Fatalf("after CleanOld: %q, GPS kept=%v, %v", ct, bytes.Contains(data, []byte("GPS-")), err)
	}
	var clean bool
	if err := pool.QueryRow(ctx, `SELECT clean FROM images WHERE id = $1`, id).Scan(&clean); err != nil || !clean {
		t.Errorf("clean = %v, %v", clean, err)
	}
}
