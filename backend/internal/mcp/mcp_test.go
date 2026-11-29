package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"time-tells/backend/internal/auth"
	"time-tells/backend/internal/db"
	"time-tells/backend/internal/fetch"
	"time-tells/backend/internal/timeline"
)

// fakeVerifier accepts "tok-<sub>" for any sub.
type fakeVerifier struct{}

func (fakeVerifier) VerifyAccessToken(_ context.Context, tok string) (auth.User, error) {
	if sub, ok := strings.CutPrefix(tok, "tok-"); ok {
		return auth.User{Sub: sub}, nil
	}
	return auth.User{}, errors.New("bad token")
}

const appURL = "https://tt.example"

func TestUnauthorized(t *testing.T) {
	h := New(Deps{Verifier: fakeVerifier{}, AppURL: appURL})
	for _, tc := range []struct{ auth, want string }{
		{"", `Bearer resource_metadata="https://tt.example/.well-known/oauth-protected-resource/mcp"`},
		{"Bearer nope", `Bearer resource_metadata="https://tt.example/.well-known/oauth-protected-resource/mcp", error="invalid_token"`},
	} {
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{}`))
		if tc.auth != "" {
			req.Header.Set("Authorization", tc.auth)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized || rec.Header().Get("WWW-Authenticate") != tc.want {
			t.Errorf("auth %q: got %d %q", tc.auth, rec.Code, rec.Header().Get("WWW-Authenticate"))
		}
		if rec.Header().Get("Access-Control-Allow-Origin") != "*" {
			t.Error("missing CORS header")
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodOptions, "/mcp", nil))
	if rec.Code != http.StatusNoContent || !strings.Contains(rec.Header().Get("Access-Control-Allow-Headers"), "Mcp-Protocol-Version") {
		t.Errorf("preflight: %d %v", rec.Code, rec.Header())
	}
}

func TestDecodeBase64(t *testing.T) {
	for _, in := range []string{"aGk=", "aGk", "data:image/png;base64,aGk=", " aG\nk= "} {
		if b, err := decodeBase64(in); err != nil || string(b) != "hi" {
			t.Errorf("%q: %q %v", in, b, err)
		}
	}
	for _, in := range []string{"", "data:image/png,hi", "!!"} {
		if _, err := decodeBase64(in); err == nil {
			t.Errorf("%q: want error", in)
		}
	}
}

type bearer struct{ tok string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.tok)
	return http.DefaultTransport.RoundTrip(r)
}

func connect(t *testing.T, url, sub string) *sdk.ClientSession {
	t.Helper()
	c := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "0"}, nil)
	cs, err := c.Connect(context.Background(), &sdk.StreamableClientTransport{Endpoint: url,
		HTTPClient: &http.Client{Transport: bearer{"tok-" + sub}}, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

// call runs a tool; wantErr means an isError result is expected (its text is returned in the map under "error").
func call(t *testing.T, cs *sdk.ClientSession, name string, args any, wantErr bool) map[string]any {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if res.IsError != wantErr {
		t.Fatalf("%s: isError=%v content=%v", name, res.IsError, res.Content[0].(*sdk.TextContent).Text)
	}
	if wantErr {
		return map[string]any{"error": res.Content[0].(*sdk.TextContent).Text}
	}
	var out map[string]any
	b, _ := json.Marshal(res.StructuredContent)
	_ = json.Unmarshal(b, &out)
	return out
}

func TestFlow(t *testing.T) {
	dsn := os.Getenv("TT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TT_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close) // registered first so it runs after the row cleanup
	suffix := time.Now().Format("150405.000000")
	alice, bob := "mcp-test-alice-"+suffix, "mcp-test-bob-"+suffix
	t.Cleanup(func() {
		for _, q := range []string{`DELETE FROM timelines WHERE owner_sub = ANY($1)`, `DELETE FROM images WHERE owner_sub = ANY($1)`} {
			if _, err := pool.Exec(ctx, q, []string{alice, bob}); err != nil {
				t.Error(err)
			}
		}
	})

	srv := httptest.NewServer(New(Deps{Store: &timeline.Store{DB: pool}, Fetch: fetch.New(timeline.MaxImageBytes),
		Verifier: fakeVerifier{}, AppURL: appURL}))
	defer srv.Close()
	cs := connect(t, srv.URL, alice)

	if cs.InitializeResult() == nil || !strings.Contains(cs.InitializeResult().Instructions, "Markdown") {
		t.Error("missing server instructions")
	}
	tools, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"list_timelines": true, "get_timeline": true, "create_timeline": true, "update_timeline": true,
		"delete_timeline": true, "add_event": true, "update_event": true, "delete_event": true, "upload_image_from_url": true, "upload_image": true}
	for _, tool := range tools.Tools {
		schema, _ := json.Marshal(tool.InputSchema)
		if !want[tool.Name] || tool.Description == "" || tool.OutputSchema == nil || !strings.Contains(string(schema), `"type":"object"`) {
			t.Errorf("unexpected tool %s: %s", tool.Name, schema)
		}
		delete(want, tool.Name)
	}
	if len(want) > 0 {
		t.Errorf("missing tools %v", want)
	}

	slug := "mcp-test-" + strings.ReplaceAll(suffix, ".", "-")
	tl := call(t, cs, "create_timeline", map[string]any{"title": "MCP test", "description": "*hi*", "slug": slug}, false)
	tlID := tl["id"].(string)
	if tl["public_url"] != appURL+"/t/"+slug {
		t.Errorf("public_url %v", tl["public_url"])
	}
	if e := call(t, cs, "create_timeline", map[string]any{"title": "dup", "slug": slug}, true); !strings.Contains(e["error"].(string), "slug already taken") {
		t.Errorf("dup slug: %v", e)
	}

	ev := call(t, cs, "add_event", map[string]any{"timeline_id": tlID, "title": "Moon", "date": "1969-07-20",
		"summary": "Landing", "story": []map[string]any{{"type": "text", "text": "Long story"}}}, false)
	evID := ev["id"].(string)
	if ev["date_precision"] != "day" || ev["story_url"] != appURL+"/t/"+slug+"/e/"+evID {
		t.Errorf("event %v", ev)
	}
	if e := call(t, cs, "add_event", map[string]any{"timeline_id": tlID, "title": "x", "date": "1969"}, true); !strings.Contains(e["error"].(string), "date must be YYYY-MM-DD") {
		t.Errorf("bad date: %v", e)
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1)))
	img := call(t, cs, "upload_image", map[string]any{"data_base64": "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())}, false)
	imgID := img["image_id"].(string)
	if img["image_url"] != appURL+"/api/images/"+imgID {
		t.Errorf("image %v", img)
	}
	if e := call(t, cs, "upload_image", map[string]any{"data_base64": base64.StdEncoding.EncodeToString([]byte("not an image"))}, true); !strings.Contains(e["error"].(string), "only PNG") {
		t.Errorf("non-image: %v", e)
	}
	if e := call(t, cs, "upload_image_from_url", map[string]any{"url": "http://127.0.0.1/x.png"}, true); !strings.Contains(e["error"].(string), "private or local") {
		t.Errorf("ssrf: %v", e)
	}

	// partial: only title + image change; summary, date and story stay
	up := call(t, cs, "update_event", map[string]any{"event_id": evID, "title": "Moon landing", "image_id": imgID}, false)
	if up["title"] != "Moon landing" || up["summary"] != "Landing" || up["date"] != "1969-07-20" || up["image_id"] != imgID || len(up["story"].([]any)) != 1 {
		t.Errorf("partial update: %v", up)
	}
	call(t, cs, "update_timeline", map[string]any{"timeline_id": tlID, "title": "MCP test 2"}, false)

	got := call(t, cs, "get_timeline", map[string]any{"timeline_id": tlID}, false)
	evs := got["events"].([]any)
	if got["title"] != "MCP test 2" || got["description"] != "*hi*" || got["slug"] != slug || len(evs) != 1 || evs[0].(map[string]any)["image_url"] != appURL+"/api/images/"+imgID {
		t.Errorf("get_timeline: %v", got)
	}
	list := call(t, cs, "list_timelines", map[string]any{}, false)
	if ts := list["timelines"].([]any); len(ts) != 1 || ts[0].(map[string]any)["event_count"] != float64(1) {
		t.Errorf("list: %v", list)
	}

	// another user sees nothing of alice's
	other := connect(t, srv.URL, bob)
	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"get_timeline", map[string]any{"timeline_id": tlID}, "timeline not found"},
		{"update_timeline", map[string]any{"timeline_id": tlID, "title": "x"}, "timeline not found"},
		{"delete_timeline", map[string]any{"timeline_id": tlID}, "timeline not found"},
		{"add_event", map[string]any{"timeline_id": tlID, "title": "x", "date": "2000-01-01"}, "timeline not found"},
		{"update_event", map[string]any{"event_id": evID, "title": "x"}, "event not found"},
		{"delete_event", map[string]any{"event_id": evID}, "event not found"},
	} {
		if e := call(t, other, c.tool, c.args, true); !strings.Contains(e["error"].(string), c.want) {
			t.Errorf("bob %s: %v", c.tool, e)
		}
	}
	if l := call(t, other, "list_timelines", map[string]any{}, false); len(l["timelines"].([]any)) != 0 {
		t.Errorf("bob list: %v", l)
	}
	// bob cannot reference alice's image either
	btl := call(t, other, "create_timeline", map[string]any{"title": "Bob " + suffix}, false)
	if e := call(t, other, "add_event", map[string]any{"timeline_id": btl["id"], "title": "x", "date": "2000-01-01", "image_id": imgID}, true); !strings.Contains(e["error"].(string), "unknown image") {
		t.Errorf("bob image: %v", e)
	}

	// remove image, clear story
	up = call(t, cs, "update_event", map[string]any{"event_id": evID, "remove_image": true, "story": []any{}}, false)
	if _, has := up["image_id"]; has || len(up["story"].([]any)) != 0 || up["story_url"] != nil {
		t.Errorf("clear: %v", up)
	}
	call(t, cs, "delete_event", map[string]any{"event_id": evID}, false)
	call(t, cs, "delete_timeline", map[string]any{"timeline_id": tlID}, false)
	call(t, cs, "get_timeline", map[string]any{"timeline_id": tlID}, true)
}

func TestMergeTranslations(t *testing.T) {
	got := merge(map[string]int{"de": 1, "fr": 2}, map[string]int{" IT ": 3, "de": 4}, []string{"FR"})
	if len(got) != 2 || got["de"] != 4 || got["it"] != 3 {
		t.Errorf("merge = %v, want de:4 it:3", got)
	}
}
