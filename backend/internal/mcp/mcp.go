// Package mcp serves the time-tells MCP server (Streamable HTTP, stateless) at /mcp.
// Every tool acts as the bearer token's user, scoped to their timelines like the REST admin API.
package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"time-tells/backend/internal/auth"
	"time-tells/backend/internal/fetch"
	"time-tells/backend/internal/timeline"
)

const version = "1.0.0"

// TokenVerifier turns an OAuth access token into the user it was issued to.
type TokenVerifier interface {
	VerifyAccessToken(ctx context.Context, token string) (auth.User, error)
}

type Deps struct {
	Store    *timeline.Store
	Fetch    *fetch.Fetcher
	Verifier TokenVerifier
	AppURL   string // no trailing slash
}

const instructions = `time-tells hosts public timelines that tell how something evolved over time (history, products, ideas).
A timeline has a title, a description and a slug; it holds dated events. Each event has a title, a date, a short summary, an optional summary image, an optional full story made of text and image blocks and optional license references (type text or image, each with an optional text and URL).
Timeline descriptions, event summaries and story text are Markdown (headings, emphasis, lists, links). No raw HTML and no Markdown images: images only via image_id from the upload tools.
Dates are YYYY-MM-DD plus a date_precision of year, month or day (for a year-only date use e.g. 1969-01-01 with precision year).
Typical flow: create_timeline -> add_event for each event -> share the public_url returned. To use an image, first call upload_image_from_url or upload_image and pass the returned image_id.
Use list_timelines / get_timeline to find ids before updating or deleting.
Languages: lang is the language of the main texts (default en). A timeline can hold translations in other languages: set them on the timeline first (translations on create_timeline / update_timeline), then per event (translations on add_event / update_event: title, summary, story, image_id for an image with text in that language). Readers see the language their browser asks for when the timeline has it, otherwise default_lang (the main language or one of the translations). Empty translated fields fall back to the main text.`

type ctxKey struct{}

// New returns the /mcp handler: bearer auth, CORS for browser clients, then the stateless MCP transport.
func New(d Deps) http.Handler {
	cache := sdk.NewSchemaCache()
	mcpHandler := sdk.NewStreamableHTTPHandler(func(r *http.Request) *sdk.Server {
		u, _ := r.Context().Value(ctxKey{}).(auth.User)
		return d.server(u.Sub, u.Name, cache)
	}, &sdk.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
		// base64 of a 10 MB image plus JSON framing
		MaxRequestBodyBytes: 15 << 20,
	})
	// RFC 9728 3.1: the metadata URL of resource <AppURL>/mcp carries the /mcp suffix
	metadata := d.AppURL + "/.well-known/oauth-protected-resource/mcp"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Mcp-Session-Id, Mcp-Protocol-Version, Mcp-Method, Mcp-Name, Last-Event-ID")
		h.Set("Access-Control-Expose-Headers", "Mcp-Session-Id, WWW-Authenticate")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		f := strings.Fields(r.Header.Get("Authorization"))
		if len(f) != 2 || !strings.EqualFold(f[0], "bearer") {
			h.Set("WWW-Authenticate", fmt.Sprintf(`Bearer resource_metadata=%q`, metadata))
			http.Error(w, "missing bearer token", http.StatusUnauthorized)
			return
		}
		u, err := d.Verifier.VerifyAccessToken(r.Context(), f[1])
		if err != nil || u.Sub == "" {
			h.Set("WWW-Authenticate", fmt.Sprintf(`Bearer resource_metadata=%q, error="invalid_token"`, metadata))
			http.Error(w, "invalid or expired token", http.StatusUnauthorized)
			return
		}
		mcpHandler.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
	})
}

// --- tool I/O types ---

type TimelineOut struct {
	ID           string                           `json:"id"`
	Slug         string                           `json:"slug"`
	Title        string                           `json:"title"`
	Description  string                           `json:"description"`
	Public       bool                             `json:"public"`
	Lang         string                           `json:"lang"`
	DefaultLang  string                           `json:"default_lang"`
	Translations map[string]timeline.TimelineText `json:"translations"`
	UpdatedAt    time.Time                        `json:"updated_at"`
	PublicURL    string                           `json:"public_url"`
}

type TimelineSummaryOut struct {
	TimelineOut
	EventCount int `json:"event_count"`
}

type StoryBlockOut struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	ImageID  string `json:"image_id,omitempty"`
	ImageURL string `json:"image_url,omitempty"`
	Caption  string `json:"caption,omitempty"`
}

type EventOut struct {
	ID            string                  `json:"id"`
	TimelineID    string                  `json:"timeline_id"`
	Title         string                  `json:"title"`
	Date          string                  `json:"date"`
	DatePrecision string                  `json:"date_precision"`
	Summary       string                  `json:"summary"`
	ImageID       string                  `json:"image_id,omitempty"`
	ImageURL      string                  `json:"image_url,omitempty"`
	Story         []StoryBlockOut         `json:"story"`
	StoryURL      string                  `json:"story_url,omitempty"`
	Licenses      []timeline.License      `json:"licenses"`
	Translations  map[string]EventTextOut `json:"translations"`
}

type EventTextOut struct {
	Title    string          `json:"title,omitempty"`
	Summary  string          `json:"summary,omitempty"`
	Story    []StoryBlockOut `json:"story,omitempty"`
	ImageID  string          `json:"image_id,omitempty"`
	ImageURL string          `json:"image_url,omitempty"`
}

type EventTextIn struct {
	Title   string         `json:"title,omitempty" jsonschema:"title in this language; empty shows the main title"`
	Summary string         `json:"summary,omitempty" jsonschema:"Markdown summary in this language; empty shows the main summary"`
	Story   []StoryBlockIn `json:"story,omitempty" jsonschema:"full story in this language as ordered blocks (own images allowed); empty shows the main story"`
	ImageID string         `json:"image_id,omitempty" jsonschema:"summary image for this language, e.g. when the image has text in it; empty shows the main image"`
}

type TimelineDetailOut struct {
	TimelineOut
	Events []EventOut `json:"events"`
}

type StoryBlockIn struct {
	Type    string `json:"type" jsonschema:"text or image"`
	Text    string `json:"text,omitempty" jsonschema:"Markdown paragraph(s), for type text"`
	ImageID string `json:"image_id,omitempty" jsonschema:"image_id from an upload tool, for type image"`
	Caption string `json:"caption,omitempty" jsonschema:"optional caption, for type image (max 300 chars)"`
}

const storyDesc = "full story as ordered blocks: {type:'text', text:'Markdown'} or {type:'image', image_id, caption}; max 50 blocks"

type listIn struct{}
type listOut struct {
	Timelines []TimelineSummaryOut `json:"timelines"`
}
type timelineIDIn struct {
	TimelineID string `json:"timeline_id" jsonschema:"timeline id (UUID) from list_timelines"`
}
type createTimelineIn struct {
	Title        string                           `json:"title" jsonschema:"timeline title"`
	Description  string                           `json:"description,omitempty" jsonschema:"Markdown introduction shown above the events"`
	Slug         string                           `json:"slug,omitempty" jsonschema:"URL slug (a-z, 0-9, single dashes); derived from the title when omitted"`
	Public       *bool                            `json:"public,omitempty" jsonschema:"list on the public home page (default true); false hides it but the URL still works"`
	Lang         string                           `json:"lang,omitempty" jsonschema:"language code of the main texts, default en"`
	DefaultLang  string                           `json:"default_lang,omitempty" jsonschema:"defaults to lang; otherwise one of the translations"`
	Translations map[string]timeline.TimelineText `json:"translations,omitempty" jsonschema:"title and description in other languages, keyed by language code"`
}
type updateTimelineIn struct {
	TimelineID   string                           `json:"timeline_id" jsonschema:"timeline id (UUID)"`
	Title        *string                          `json:"title,omitempty" jsonschema:"new title; omit to keep"`
	Description  *string                          `json:"description,omitempty" jsonschema:"new Markdown description; omit to keep"`
	Slug         *string                          `json:"slug,omitempty" jsonschema:"new slug; omit to keep (changing it changes the public URL)"`
	Public       *bool                            `json:"public,omitempty" jsonschema:"list on the public home page; omit to keep"`
	Lang         *string                          `json:"lang,omitempty" jsonschema:"new language code of the main texts; omit to keep"`
	DefaultLang  *string                          `json:"default_lang,omitempty" jsonschema:"new default language; omit to keep"`
	Translations map[string]timeline.TimelineText `json:"translations,omitempty" jsonschema:"sets these languages (title and description each), others are kept"`
	RemoveLangs  []string                         `json:"remove_translations,omitempty" jsonschema:"language codes whose translations are removed"`
}
type addEventIn struct {
	TimelineID    string                 `json:"timeline_id" jsonschema:"timeline id (UUID)"`
	Title         string                 `json:"title" jsonschema:"event title"`
	Date          string                 `json:"date" jsonschema:"YYYY-MM-DD"`
	DatePrecision string                 `json:"date_precision,omitempty" jsonschema:"year, month or day (default day)"`
	Summary       string                 `json:"summary,omitempty" jsonschema:"short Markdown summary shown on the timeline"`
	ImageID       string                 `json:"image_id,omitempty" jsonschema:"summary image, image_id from an upload tool"`
	Story         []StoryBlockIn         `json:"story,omitempty" jsonschema:"optional full story as ordered blocks; max 50 blocks"`
	Licenses      []timeline.License     `json:"licenses,omitempty" jsonschema:"optional license references for the event's text and images; max 20"`
	Translations  map[string]EventTextIn `json:"translations,omitempty" jsonschema:"optional texts in other languages, keyed by language code (the timeline must have that translation)"`
}
type updateEventIn struct {
	EventID       string                 `json:"event_id" jsonschema:"event id (UUID) from get_timeline"`
	Title         *string                `json:"title,omitempty" jsonschema:"new title; omit to keep"`
	Date          *string                `json:"date,omitempty" jsonschema:"new date YYYY-MM-DD; omit to keep"`
	DatePrecision *string                `json:"date_precision,omitempty" jsonschema:"year, month or day; omit to keep"`
	Summary       *string                `json:"summary,omitempty" jsonschema:"new Markdown summary; omit to keep"`
	ImageID       *string                `json:"image_id,omitempty" jsonschema:"new summary image_id; omit to keep"`
	RemoveImage   bool                   `json:"remove_image,omitempty" jsonschema:"true removes the summary image"`
	Story         []StoryBlockIn         `json:"story,omitempty" jsonschema:"when given, replaces the whole story (pass [] to remove it); omit to keep"`
	Licenses      []timeline.License     `json:"licenses,omitempty" jsonschema:"when given, replaces all license references (pass [] to remove them); omit to keep"`
	Translations  map[string]EventTextIn `json:"translations,omitempty" jsonschema:"sets these languages (each replaced as a whole), others are kept"`
	RemoveLangs   []string               `json:"remove_translations,omitempty" jsonschema:"language codes whose translations are removed"`
}
type eventIDIn struct {
	EventID string `json:"event_id" jsonschema:"event id (UUID)"`
}
type imageURLIn struct {
	URL string `json:"url" jsonschema:"public http(s) URL of a PNG, JPEG, WebP or GIF image (max 10 MB)"`
}
type imageDataIn struct {
	DataBase64 string `json:"data_base64" jsonschema:"base64 image bytes; a data:image/...;base64, prefix is accepted"`
	Filename   string `json:"filename,omitempty" jsonschema:"optional original file name (informational; the type is detected from the bytes)"`
}
type imageOut struct {
	ImageID  string `json:"image_id"`
	ImageURL string `json:"image_url"`
}
type deletedOut struct {
	Deleted string `json:"deleted"`
}

// --- server ---

func ptr[T any](v T) *T { return &v }

func (d Deps) server(owner, ownerName string, cache *sdk.SchemaCache) *sdk.Server {
	s := sdk.NewServer(&sdk.Implementation{Name: "time-tells", Title: "time-tells", Version: version},
		&sdk.ServerOptions{Instructions: instructions, SchemaCache: cache, Capabilities: &sdk.ServerCapabilities{}})
	st := d.Store
	closed := ptr(false)
	read := &sdk.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: closed}
	additive := &sdk.ToolAnnotations{DestructiveHint: ptr(false), OpenWorldHint: closed}
	update := &sdk.ToolAnnotations{IdempotentHint: true, OpenWorldHint: closed}
	del := &sdk.ToolAnnotations{DestructiveHint: ptr(true), IdempotentHint: true, OpenWorldHint: closed}

	sdk.AddTool(s, &sdk.Tool{Name: "list_timelines", Annotations: read,
		Description: "List your timelines (newest updated first) with id, slug, title, description, event count and public URL."},
		func(ctx context.Context, _ *sdk.CallToolRequest, _ listIn) (*sdk.CallToolResult, listOut, error) {
			list, err := st.List(ctx, owner)
			if err != nil {
				return nil, listOut{}, toolErr("list_timelines", err, "")
			}
			out := listOut{Timelines: []TimelineSummaryOut{}}
			for _, t := range list {
				out.Timelines = append(out.Timelines, TimelineSummaryOut{d.timeline(t.Timeline), t.EventCount})
			}
			return result(fmt.Sprintf("%d timeline(s).", len(out.Timelines)), out)
		})

	sdk.AddTool(s, &sdk.Tool{Name: "get_timeline", Annotations: read,
		Description: "Get one of your timelines with all events (dates, summaries, image ids/URLs, story blocks, story URLs) and its public URL."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in timelineIDIn) (*sdk.CallToolResult, TimelineDetailOut, error) {
			t, err := st.GetOwned(ctx, owner, strings.TrimSpace(in.TimelineID))
			if err != nil {
				return nil, TimelineDetailOut{}, toolErr("get_timeline", err, "timeline")
			}
			out := d.detail(t)
			return result(fmt.Sprintf("Timeline %q with %d event(s): %s", t.Title, len(t.Events), out.PublicURL), out)
		})

	sdk.AddTool(s, &sdk.Tool{Name: "create_timeline", Annotations: additive,
		Description: "Create a new timeline (listed on the home page unless public is false; always reachable by its URL). Returns its id and public_url; then add events with add_event."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in createTimelineIn) (*sdk.CallToolResult, TimelineOut, error) {
			t, err := st.Create(ctx, owner, ownerName, timeline.TimelineInput{Title: in.Title, Description: in.Description, Slug: in.Slug, Public: in.Public,
				Lang: in.Lang, DefaultLang: in.DefaultLang, Translations: in.Translations})
			if err != nil {
				return nil, TimelineOut{}, toolErr("create_timeline", err, "timeline")
			}
			out := d.timeline(t)
			return result(fmt.Sprintf("Created timeline %q (id %s): %s", t.Title, t.ID, out.PublicURL), out)
		})

	sdk.AddTool(s, &sdk.Tool{Name: "update_timeline", Annotations: update,
		Description: "Change a timeline's title, description, slug, languages and/or translations. Only the fields you pass change; omitted fields keep their value."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in updateTimelineIn) (*sdk.CallToolResult, TimelineOut, error) {
			cur, err := st.GetOwned(ctx, owner, strings.TrimSpace(in.TimelineID))
			if err != nil {
				return nil, TimelineOut{}, toolErr("update_timeline", err, "timeline")
			}
			ti := timeline.TimelineInput{Title: cur.Title, Description: cur.Description, Slug: cur.Slug, Public: in.Public,
				Lang: cur.Lang, DefaultLang: cur.DefaultLang, Translations: merge(cur.Translations, in.Translations, in.RemoveLangs)}
			set(&ti.Title, in.Title)
			set(&ti.Description, in.Description)
			set(&ti.Slug, in.Slug)
			set(&ti.Lang, in.Lang)
			set(&ti.DefaultLang, in.DefaultLang)
			t, err := st.Update(ctx, owner, ownerName, cur.ID, ti)
			if err != nil {
				return nil, TimelineOut{}, toolErr("update_timeline", err, "timeline")
			}
			out := d.timeline(t)
			return result(fmt.Sprintf("Updated timeline %q: %s", t.Title, out.PublicURL), out)
		})

	sdk.AddTool(s, &sdk.Tool{Name: "delete_timeline", Annotations: del,
		Description: "Permanently delete a timeline and all its events. Cannot be undone."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in timelineIDIn) (*sdk.CallToolResult, deletedOut, error) {
			if err := st.Delete(ctx, owner, strings.TrimSpace(in.TimelineID)); err != nil {
				return nil, deletedOut{}, toolErr("delete_timeline", err, "timeline")
			}
			return result("Timeline deleted.", deletedOut{Deleted: in.TimelineID})
		})

	sdk.AddTool(s, &sdk.Tool{Name: "add_event", Annotations: additive,
		Description: "Add an event to a timeline. Events are ordered by date automatically. summary is a short Markdown text; story is the optional longer article (" + storyDesc + "). Images must be uploaded first."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in addEventIn) (*sdk.CallToolResult, EventOut, error) {
			ei := timeline.EventInput{Title: in.Title, EventDate: strings.TrimSpace(in.Date), DatePrecision: in.DatePrecision,
				Body: in.Summary, Story: storyIn(in.Story), Licenses: in.Licenses, Translations: eventTextsIn(in.Translations)}
			if ei.DatePrecision == "" {
				ei.DatePrecision = "day"
			}
			if in.ImageID != "" {
				ei.ImageID = &in.ImageID
			}
			e, err := st.CreateEvent(ctx, owner, strings.TrimSpace(in.TimelineID), ei)
			if err != nil {
				return nil, EventOut{}, toolErr("add_event", err, "timeline")
			}
			out, err := d.eventWithSlug(ctx, owner, e)
			if err != nil {
				return nil, EventOut{}, toolErr("add_event", err, "")
			}
			return result(fmt.Sprintf("Added event %q (id %s) on %s.", e.Title, e.ID, e.EventDate), out)
		})

	sdk.AddTool(s, &sdk.Tool{Name: "update_event", Annotations: update,
		Description: "Change an event. Only the fields you pass change. story, when given, replaces the whole story (" + storyDesc + "). remove_image: true clears the summary image."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in updateEventIn) (*sdk.CallToolResult, EventOut, error) {
			cur, err := st.GetEvent(ctx, owner, strings.TrimSpace(in.EventID))
			if err != nil {
				return nil, EventOut{}, toolErr("update_event", err, "event")
			}
			ei := timeline.EventInput{Title: cur.Title, EventDate: cur.EventDate, DatePrecision: cur.DatePrecision,
				Body: cur.Body, ImageID: cur.ImageID, Story: cur.Story, Licenses: cur.Licenses,
				Translations: merge(cur.Translations, eventTextsIn(in.Translations), in.RemoveLangs)}
			set(&ei.Title, in.Title)
			set(&ei.EventDate, in.Date)
			set(&ei.DatePrecision, in.DatePrecision)
			set(&ei.Body, in.Summary)
			if in.ImageID != nil {
				ei.ImageID = in.ImageID
			}
			if in.RemoveImage {
				ei.ImageID = nil
			}
			if in.Story != nil {
				ei.Story = storyIn(in.Story)
			}
			if in.Licenses != nil {
				ei.Licenses = in.Licenses
			}
			e, err := st.UpdateEvent(ctx, owner, cur.ID, ei)
			if err != nil {
				return nil, EventOut{}, toolErr("update_event", err, "event")
			}
			out, err := d.eventWithSlug(ctx, owner, e)
			if err != nil {
				return nil, EventOut{}, toolErr("update_event", err, "")
			}
			return result(fmt.Sprintf("Updated event %q.", e.Title), out)
		})

	sdk.AddTool(s, &sdk.Tool{Name: "delete_event", Annotations: del,
		Description: "Permanently delete one event. Cannot be undone."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in eventIDIn) (*sdk.CallToolResult, deletedOut, error) {
			if err := st.DeleteEvent(ctx, owner, strings.TrimSpace(in.EventID)); err != nil {
				return nil, deletedOut{}, toolErr("delete_event", err, "event")
			}
			return result("Event deleted.", deletedOut{Deleted: in.EventID})
		})

	sdk.AddTool(s, &sdk.Tool{Name: "upload_image_from_url", Annotations: &sdk.ToolAnnotations{DestructiveHint: ptr(false)},
		Description: "Download an image (PNG, JPEG, WebP or GIF, max 10 MB) from a public URL and store it. Returns image_id for add_event/update_event (image_id or story image blocks)."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in imageURLIn) (*sdk.CallToolResult, imageOut, error) {
			data, err := d.Fetch.Get(ctx, strings.TrimSpace(in.URL))
			switch {
			case err == nil:
			case errors.Is(err, fetch.ErrTooLarge):
				return nil, imageOut{}, errors.New("image too large (max 10 MB)")
			case errors.Is(err, fetch.ErrBadURL), errors.Is(err, fetch.ErrBlocked):
				return nil, imageOut{}, err
			default:
				log.Printf("WARN mcp upload_image_from_url: %v", err)
				return nil, imageOut{}, fetch.ErrUpstream
			}
			return d.saveImage(ctx, owner, data)
		})

	sdk.AddTool(s, &sdk.Tool{Name: "upload_image", Annotations: additive,
		Description: "Store an image given as base64 (PNG, JPEG, WebP or GIF, max 10 MB decoded). Returns image_id for add_event/update_event. Prefer upload_image_from_url when the image is online."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in imageDataIn) (*sdk.CallToolResult, imageOut, error) {
			data, err := decodeBase64(in.DataBase64)
			if err != nil {
				return nil, imageOut{}, err
			}
			return d.saveImage(ctx, owner, data)
		})
	return s
}

// --- helpers ---

func set(dst *string, v *string) {
	if v != nil {
		*dst = *v
	}
}

// merge sets the languages in add on a copy of cur, then drops those in remove.
func merge[T any](cur, add map[string]T, remove []string) map[string]T {
	out := map[string]T{}
	for l, t := range cur {
		out[l] = t
	}
	for l, t := range add {
		out[strings.ToLower(strings.TrimSpace(l))] = t
	}
	for _, l := range remove {
		delete(out, strings.ToLower(strings.TrimSpace(l)))
	}
	return out
}

func eventTextsIn(in map[string]EventTextIn) map[string]timeline.EventText {
	out := map[string]timeline.EventText{}
	for l, t := range in {
		out[l] = timeline.EventText{Title: t.Title, Body: t.Summary, Story: storyIn(t.Story), ImageID: ptr(t.ImageID)}
	}
	return out
}

func result[T any](summary string, out T) (*sdk.CallToolResult, T, error) {
	b, _ := json.Marshal(out)
	return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: summary}, &sdk.TextContent{Text: string(b)}}}, out, nil
}

// mcpNames renames REST field names in domain messages to the tool parameter names.
var mcpNames = strings.NewReplacer("eventDate", "date", "datePrecision", "date_precision")

// toolErr turns a domain error into a plain message for the model; internal errors are logged, not shown.
func toolErr(tool string, err error, what string) error {
	var invalid timeline.InvalidError
	switch {
	case errors.Is(err, timeline.ErrNotFound) && what != "":
		return fmt.Errorf("%s not found (check the id with list_timelines / get_timeline)", what)
	case errors.Is(err, timeline.ErrSlugTaken):
		return errors.New("slug already taken, choose another")
	case errors.As(err, &invalid) && invalid == "unknown image":
		return errors.New("unknown image: upload it first with upload_image or upload_image_from_url and pass the returned image_id")
	case errors.As(err, &invalid):
		return errors.New(mcpNames.Replace(invalid.Error()))
	}
	log.Printf("ERROR mcp %s: %v", tool, err)
	return errors.New("internal error, please try again later")
}

func decodeBase64(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if rest, ok := strings.CutPrefix(s, "data:"); ok {
		meta, payload, found := strings.Cut(rest, ",")
		if !found || !strings.HasSuffix(meta, ";base64") {
			return nil, errors.New("data URL must be base64 encoded (data:image/...;base64,...)")
		}
		s = payload
	}
	s = strings.Join(strings.Fields(s), "")
	if base64.RawStdEncoding.DecodedLen(len(s)) > timeline.MaxImageBytes+3 {
		return nil, errors.New("image too large (max 10 MB)")
	}
	data, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(s, "="))
	if err != nil || len(data) == 0 {
		return nil, errors.New("data_base64 is not valid base64")
	}
	return data, nil
}

func (d Deps) saveImage(ctx context.Context, owner string, data []byte) (*sdk.CallToolResult, imageOut, error) {
	id, err := d.Store.SaveUpload(ctx, owner, data)
	if err != nil {
		return nil, imageOut{}, toolErr("upload_image", err, "")
	}
	out := imageOut{ImageID: id, ImageURL: d.imageURL(id)}
	return result("Image stored; use image_id "+id+".", out)
}

func (d Deps) imageURL(id string) string { return d.AppURL + "/api/images/" + id }

func (d Deps) timeline(t timeline.Timeline) TimelineOut {
	return TimelineOut{ID: t.ID, Slug: t.Slug, Title: t.Title, Description: t.Description, Public: t.Public, UpdatedAt: t.UpdatedAt,
		Lang: t.Lang, DefaultLang: t.DefaultLang, Translations: t.Translations,
		PublicURL: d.AppURL + "/t/" + t.Slug}
}

func (d Deps) detail(t timeline.Detail) TimelineDetailOut {
	out := TimelineDetailOut{TimelineOut: d.timeline(t.Timeline), Events: []EventOut{}}
	for _, e := range t.Events {
		out.Events = append(out.Events, d.event(out.PublicURL, e))
	}
	return out
}

func (d Deps) eventWithSlug(ctx context.Context, owner string, e timeline.Event) (EventOut, error) {
	t, err := d.Store.GetOwned(ctx, owner, e.TimelineID)
	if err != nil {
		return EventOut{}, err
	}
	return d.event(d.timeline(t.Timeline).PublicURL, e), nil
}

func (d Deps) event(publicURL string, e timeline.Event) EventOut {
	out := EventOut{ID: e.ID, TimelineID: e.TimelineID, Title: e.Title, Date: e.EventDate, DatePrecision: e.DatePrecision,
		Summary: e.Body, Story: d.story(e.Story), Licenses: e.Licenses, Translations: map[string]EventTextOut{}}
	if e.ImageID != nil {
		out.ImageID, out.ImageURL = *e.ImageID, d.imageURL(*e.ImageID)
	}
	for l, t := range e.Translations {
		to := EventTextOut{Title: t.Title, Summary: t.Body, Story: d.story(t.Story)}
		if t.ImageID != nil {
			to.ImageID, to.ImageURL = *t.ImageID, d.imageURL(*t.ImageID)
		}
		out.Translations[l] = to
	}
	if len(e.Story) > 0 {
		out.StoryURL = publicURL + "/e/" + e.ID
	}
	return out
}

func (d Deps) story(in []timeline.StoryBlock) []StoryBlockOut {
	out := []StoryBlockOut{}
	for _, b := range in {
		sb := StoryBlockOut{Type: b.Type}
		if b.Text != nil {
			sb.Text = *b.Text
		}
		if b.ImageID != nil {
			sb.ImageID, sb.ImageURL = *b.ImageID, d.imageURL(*b.ImageID)
		}
		if b.Caption != nil {
			sb.Caption = *b.Caption
		}
		out = append(out, sb)
	}
	return out
}

func storyIn(in []StoryBlockIn) []timeline.StoryBlock {
	out := make([]timeline.StoryBlock, 0, len(in))
	for _, b := range in {
		out = append(out, timeline.StoryBlock{Type: b.Type, Text: ptr(b.Text), ImageID: ptr(b.ImageID), Caption: ptr(b.Caption)})
	}
	return out
}
