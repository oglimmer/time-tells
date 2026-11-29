package timeline

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Timeline struct {
	ID           string                  `json:"id"`
	Slug         string                  `json:"slug"`
	Title        string                  `json:"title"`
	Description  string                  `json:"description"`
	Public       bool                    `json:"public"`
	OwnerName    string                  `json:"ownerName"`
	Lang         string                  `json:"lang"`
	DefaultLang  string                  `json:"defaultLang"`
	Translations map[string]TimelineText `json:"translations"`
	CreatedAt    time.Time               `json:"createdAt"`
	UpdatedAt    time.Time               `json:"updatedAt"`
}

type Summary struct {
	Timeline
	EventCount int  `json:"eventCount"`
	FirstYear  *int `json:"firstYear"` // nil when there are no events
	LastYear   *int `json:"lastYear"`
}

type Event struct {
	ID            string               `json:"id"`
	TimelineID    string               `json:"timelineId"`
	Title         string               `json:"title"`
	EventDate     string               `json:"eventDate"`
	DatePrecision string               `json:"datePrecision"`
	Body          string               `json:"body"`
	ImageID       *string              `json:"imageId"`
	Story         []StoryBlock         `json:"story"`
	Licenses      []License            `json:"licenses"`
	Translations  map[string]EventText `json:"translations"`
}

type Detail struct {
	Timeline
	Events []Event `json:"events"`
}

type Store struct{ DB *pgxpool.Pool }

const tlCols = `t.id::text, t.slug, t.title, t.description, t.public, t.owner_name, t.lang, COALESCE(NULLIF(t.default_lang, ''), t.lang), t.translations, t.created_at, t.updated_at`
const evCols = `e.id::text, e.timeline_id::text, e.title, to_char(e.event_date, 'YYYY-MM-DD'), e.date_precision, e.body, e.image_id::text, e.story, e.licenses, e.translations`

func scanTimeline(row pgx.Row) (Timeline, error) {
	var t Timeline
	err := row.Scan(&t.ID, &t.Slug, &t.Title, &t.Description, &t.Public, &t.OwnerName, &t.Lang, &t.DefaultLang, &t.Translations, &t.CreatedAt, &t.UpdatedAt)
	return t, notFound(err)
}

func scanEvent(row pgx.Row) (Event, error) {
	var e Event
	err := row.Scan(&e.ID, &e.TimelineID, &e.Title, &e.EventDate, &e.DatePrecision, &e.Body, &e.ImageID, &e.Story, &e.Licenses, &e.Translations)
	return e, notFound(err)
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func slugErr(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return ErrSlugTaken
	}
	return err
}

// List returns timelines newest-updated first; owner "" means all public ones.
func (s *Store) List(ctx context.Context, owner string) ([]Summary, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+tlCols+`, ev.n, ev.first, ev.last
		FROM timelines t, LATERAL (SELECT count(*) n, extract(year FROM min(e.event_date))::int first,
			extract(year FROM max(e.event_date))::int last FROM events e WHERE e.timeline_id = t.id) ev
		WHERE ($1 = '' AND t.public) OR t.owner_sub = $1 ORDER BY t.updated_at DESC`, owner)
	if err != nil {
		return nil, err
	}
	out := []Summary{}
	for rows.Next() {
		var x Summary
		if err := rows.Scan(&x.ID, &x.Slug, &x.Title, &x.Description, &x.Public, &x.OwnerName, &x.Lang, &x.DefaultLang, &x.Translations, &x.CreatedAt, &x.UpdatedAt, &x.EventCount, &x.FirstYear, &x.LastYear); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) GetBySlug(ctx context.Context, slug string) (Detail, error) {
	t, err := scanTimeline(s.DB.QueryRow(ctx, `SELECT `+tlCols+` FROM timelines t WHERE t.slug = $1`, slug))
	if err != nil {
		return Detail{}, err
	}
	return s.withEvents(ctx, t)
}

func (s *Store) GetOwned(ctx context.Context, owner, id string) (Detail, error) {
	if !ValidID(id) {
		return Detail{}, ErrNotFound
	}
	t, err := scanTimeline(s.DB.QueryRow(ctx, `SELECT `+tlCols+` FROM timelines t WHERE t.id = $1 AND t.owner_sub = $2`, id, owner))
	if err != nil {
		return Detail{}, err
	}
	return s.withEvents(ctx, t)
}

func (s *Store) withEvents(ctx context.Context, t Timeline) (Detail, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+evCols+` FROM events e WHERE e.timeline_id = $1 ORDER BY e.event_date, e.created_at`, t.ID)
	if err != nil {
		return Detail{}, err
	}
	d := Detail{Timeline: t, Events: []Event{}}
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return Detail{}, err
		}
		d.Events = append(d.Events, e)
	}
	return d, rows.Err()
}

func (s *Store) Create(ctx context.Context, owner, ownerName string, in TimelineInput) (Timeline, error) {
	if err := in.normalize(); err != nil {
		return Timeline{}, err
	}
	t, err := scanTimeline(s.DB.QueryRow(ctx, `INSERT INTO timelines AS t (slug, title, description, owner_sub, owner_name, public, lang, default_lang, translations)
		VALUES ($1, $2, $3, $4, $5, COALESCE($6, true), $7, $8, $9) RETURNING `+tlCols, in.Slug, in.Title, in.Description, owner, ownerName, in.Public, in.Lang, in.DefaultLang, in.Translations))
	return t, slugErr(err)
}

// Update also refreshes the author name, so rows made before it was stored fill in.
func (s *Store) Update(ctx context.Context, owner, ownerName, id string, in TimelineInput) (Timeline, error) {
	if !ValidID(id) {
		return Timeline{}, ErrNotFound
	}
	if err := in.normalize(); err != nil {
		return Timeline{}, err
	}
	t, err := scanTimeline(s.DB.QueryRow(ctx, `UPDATE timelines t SET slug = $3, title = $4, description = $5, public = COALESCE($6, t.public), owner_name = COALESCE(NULLIF($7, ''), t.owner_name),
		lang = $8, default_lang = $9, translations = $10, updated_at = now()
		WHERE t.id = $1 AND t.owner_sub = $2 RETURNING `+tlCols, id, owner, in.Slug, in.Title, in.Description, in.Public, ownerName, in.Lang, in.DefaultLang, in.Translations))
	return t, slugErr(err)
}

func (s *Store) Delete(ctx context.Context, owner, id string) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	tag, err := s.DB.Exec(ctx, `DELETE FROM timelines WHERE id = $1 AND owner_sub = $2`, id, owner)
	if err == nil && tag.RowsAffected() == 0 {
		err = ErrNotFound
	}
	return err
}

// DeleteOwner removes every timeline (events cascade) and image of owner, in one statement.
func (s *Store) DeleteOwner(ctx context.Context, owner string) error {
	_, err := s.DB.Exec(ctx, `WITH t AS (DELETE FROM timelines WHERE owner_sub = $1)
		DELETE FROM images WHERE owner_sub = $1`, owner)
	return err
}

func (s *Store) checkEvent(ctx context.Context, owner string, in *EventInput) error {
	if err := in.normalize(); err != nil {
		return err
	}
	ids := in.imageIDs()
	if len(ids) == 0 {
		return nil
	}
	var missing bool
	if err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM unnest($1::uuid[]) AS want(id)
		WHERE NOT EXISTS (SELECT 1 FROM images i WHERE i.id = want.id AND i.owner_sub = $2))`, ids, owner).Scan(&missing); err != nil {
		return err
	}
	if missing {
		return InvalidError("unknown image")
	}
	return nil
}

// touchSQL bumps the timeline's updated_at in the same statement as the event write (CTE "e"),
// so a failure can never report an error for a write that already happened.
const touchSQL = `, u AS (UPDATE timelines SET updated_at = now() WHERE id IN (SELECT timeline_id FROM e))`

func (s *Store) CreateEvent(ctx context.Context, owner, timelineID string, in EventInput) (Event, error) {
	if !ValidID(timelineID) {
		return Event{}, ErrNotFound
	}
	if err := s.checkEvent(ctx, owner, &in); err != nil {
		return Event{}, err
	}
	return scanEvent(s.DB.QueryRow(ctx, `WITH e AS (INSERT INTO events (timeline_id, title, event_date, date_precision, body, image_id, story, licenses, translations)
		SELECT t.id, $3, $4, $5, $6, $7, $8, $9, $10 FROM timelines t WHERE t.id = $1 AND t.owner_sub = $2 RETURNING *)`+touchSQL+`
		SELECT `+evCols+` FROM e`, timelineID, owner, in.Title, in.EventDate, in.DatePrecision, in.Body, in.ImageID, in.Story, in.Licenses, in.Translations))
}

func (s *Store) UpdateEvent(ctx context.Context, owner, id string, in EventInput) (Event, error) {
	if !ValidID(id) {
		return Event{}, ErrNotFound
	}
	if err := s.checkEvent(ctx, owner, &in); err != nil {
		return Event{}, err
	}
	return scanEvent(s.DB.QueryRow(ctx, `WITH e AS (UPDATE events e SET title = $3, event_date = $4, date_precision = $5, body = $6, image_id = $7, story = $8, licenses = $9, translations = $10, updated_at = now()
		FROM timelines t WHERE e.id = $1 AND e.timeline_id = t.id AND t.owner_sub = $2 RETURNING e.*)`+touchSQL+`
		SELECT `+evCols+` FROM e`, id, owner, in.Title, in.EventDate, in.DatePrecision, in.Body, in.ImageID, in.Story, in.Licenses, in.Translations))
}

func (s *Store) DeleteEvent(ctx context.Context, owner, id string) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	var timelineID string
	return notFound(s.DB.QueryRow(ctx, `WITH e AS (DELETE FROM events e USING timelines t WHERE e.id = $1 AND e.timeline_id = t.id AND t.owner_sub = $2
		RETURNING e.timeline_id)`+touchSQL+` SELECT timeline_id::text FROM e`, id, owner).Scan(&timelineID))
}

func (s *Store) SaveImage(ctx context.Context, owner, contentType string, data []byte) (string, error) {
	var id string
	err := s.DB.QueryRow(ctx, `INSERT INTO images (owner_sub, content_type, data, clean) VALUES ($1, $2, $3, true) RETURNING id::text`,
		owner, contentType, data).Scan(&id)
	return id, err
}

func (s *Store) Image(ctx context.Context, id string) (contentType string, data []byte, err error) {
	if !ValidID(id) {
		return "", nil, ErrNotFound
	}
	err = s.DB.QueryRow(ctx, `SELECT content_type, data FROM images WHERE id = $1`, id).Scan(&contentType, &data)
	return contentType, data, notFound(err)
}

func (s *Store) GetEvent(ctx context.Context, owner, id string) (Event, error) {
	if !ValidID(id) {
		return Event{}, ErrNotFound
	}
	return scanEvent(s.DB.QueryRow(ctx, `SELECT `+evCols+` FROM events e JOIN timelines t ON t.id = e.timeline_id
		WHERE e.id = $1 AND t.owner_sub = $2`, id, owner))
}

// MaxImageBytes caps every stored image, however it arrives.
const MaxImageBytes = 10 << 20

var allowedImages = map[string]bool{"image/png": true, "image/jpeg": true, "image/webp": true, "image/gif": true}

// SaveUpload sniffs the bytes (never trusting a client or remote Content-Type), cleans and stores allowed images.
func (s *Store) SaveUpload(ctx context.Context, owner string, data []byte) (string, error) {
	if len(data) > MaxImageBytes {
		return "", InvalidError("image too large (max 10 MB)")
	}
	ct := http.DetectContentType(data)
	if !allowedImages[ct] {
		return "", InvalidError("only PNG, JPEG, WebP and GIF images are allowed")
	}
	ct, data, err := cleanImage(ct, data)
	if err != nil {
		return "", err
	}
	return s.SaveImage(ctx, owner, ct, data)
}

// CleanOld runs cleanImage once over images stored before uploads were cleaned (full size, EXIF/GPS kept).
// An image that fails stays as it is and is retried on the next start.
func (s *Store) CleanOld(ctx context.Context) {
	rows, err := s.DB.Query(ctx, `SELECT id::text FROM images WHERE NOT clean`)
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string]) // CollectRows also reports the Query error
	if err != nil {
		log.Printf("WARN clean old images: %v", err)
		return
	}
	n := 0
	for _, id := range ids {
		ct, data, err := s.Image(ctx, id)
		if err == nil {
			ct, data, err = cleanImage(ct, data)
		}
		if err == nil {
			_, err = s.DB.Exec(ctx, `UPDATE images SET content_type = $2, data = $3, clean = true WHERE id = $1 AND NOT clean`, id, ct, data)
		}
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			log.Printf("WARN clean image %s: %v", id, err)
			continue
		}
		n++
	}
	if n > 0 {
		log.Printf("INFO cleaned %d old image(s): metadata removed, long edge max %d px", n, maxEdge)
	}
}
