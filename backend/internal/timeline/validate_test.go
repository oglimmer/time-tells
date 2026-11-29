package timeline

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestDeriveSlug(t *testing.T) {
	for in, want := range map[string]string{
		"History of Rome":       "history-of-rome",
		"  --Hello,  World!-- ": "hello-world",
		"2024 Q1 / Q2":          "2024-q1-q2",
		"!!!":                   "",
	} {
		if got := DeriveSlug(in); got != want {
			t.Errorf("DeriveSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTimelineInputNormalize(t *testing.T) {
	in := TimelineInput{Title: " My Life "}
	if err := in.normalize(); err != nil || in.Slug != "my-life" || in.Title != "My Life" {
		t.Fatalf("got %+v, %v", in, err)
	}
	var inv InvalidError
	for _, bad := range []TimelineInput{
		{Title: ""},
		{Title: "x", Slug: "Bad Slug"},
		{Title: "x", Slug: "a--b"},
		{Title: "x", Slug: "-a"},
		{Title: "!!!"}, // nothing derivable
	} {
		if err := bad.normalize(); !errors.As(err, &inv) {
			t.Errorf("%+v: want InvalidError, got %v", bad, err)
		}
	}
}

func TestEventInputNormalize(t *testing.T) {
	empty := ""
	ok := EventInput{Title: "x", EventDate: "2020-02-29", DatePrecision: "day", ImageID: &empty}
	if err := ok.normalize(); err != nil || ok.ImageID != nil {
		t.Fatalf("got %+v, %v", ok, err)
	}
	bad := "nope"
	for _, in := range []EventInput{
		{Title: "x", EventDate: "2021-02-29", DatePrecision: "day"},
		{Title: "x", EventDate: "2021-01-01", DatePrecision: "week"},
		{Title: "x", EventDate: "2021-01-01", DatePrecision: "year", ImageID: &bad},
	} {
		if err := in.normalize(); err == nil {
			t.Errorf("%+v: want error", in)
		}
	}
}

func TestStoryNormalize(t *testing.T) {
	s := func(v string) *string { return &v }
	id := "11111111-2222-3333-4444-555555555555"
	in := EventInput{Title: "x", EventDate: "2021-01-01", DatePrecision: "day", Story: []StoryBlock{
		{Type: "text", Text: s("  hello  "), Caption: s("ignored")},
		{Type: "text", Text: s("   ")},
		{Type: "text"},
		{Type: "image", ImageID: &id, Caption: s(" cap "), Text: s("ignored")},
		{Type: "image", ImageID: &id},
	}}
	if err := in.normalize(); err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(in.Story)
	want := `[{"type":"text","text":"hello"},{"type":"image","imageId":"` + id + `","caption":"cap"},{"type":"image","imageId":"` + id + `","caption":""}]`
	if string(got) != want {
		t.Fatalf("got %s\nwant %s", got, want)
	}

	empty := EventInput{Title: "x", EventDate: "2021-01-01", DatePrecision: "day"}
	if err := empty.normalize(); err != nil || empty.Story == nil || len(empty.Story) != 0 {
		t.Fatalf("nil story: got %#v, %v", empty.Story, err)
	}

	many := make([]StoryBlock, 51)
	for i := range many {
		many[i] = StoryBlock{Type: "text", Text: s("a")}
	}
	var inv InvalidError
	for name, story := range map[string][]StoryBlock{
		"too many blocks": many,
		"bad type":        {{Type: "video"}},
		"long text":       {{Type: "text", Text: s(strings.Repeat("é", 20001))}},
		"long caption":    {{Type: "image", ImageID: &id, Caption: s(strings.Repeat("x", 301))}},
		"bad uuid":        {{Type: "image", ImageID: s("nope")}},
		"missing imageId": {{Type: "image"}},
	} {
		in := EventInput{Title: "x", EventDate: "2021-01-01", DatePrecision: "day", Story: story}
		if err := in.normalize(); !errors.As(err, &inv) {
			t.Errorf("%s: want InvalidError, got %v", name, err)
		}
	}
	edge := EventInput{Title: "x", EventDate: "2021-01-01", DatePrecision: "day", Story: []StoryBlock{
		{Type: "text", Text: s(strings.Repeat("é", 20000))},
		{Type: "image", ImageID: &id, Caption: s(strings.Repeat("x", 300))},
	}}
	if err := edge.normalize(); err != nil {
		t.Errorf("limits exactly: %v", err)
	}
}

func TestLicensesNormalize(t *testing.T) {
	got, err := normalizeLicenses([]License{
		{Type: "image", Text: " CC BY 4.0 ", URL: " https://creativecommons.org/licenses/by/4.0/ "},
		{Type: "text", Text: "  "}, // empty: dropped
		{Type: "text", URL: "http://example.com"},
	})
	if err != nil || len(got) != 2 || got[0].Text != "CC BY 4.0" || got[0].URL != "https://creativecommons.org/licenses/by/4.0/" {
		t.Fatalf("got %+v, %v", got, err)
	}
	var inv InvalidError
	for _, bad := range []License{
		{Type: "audio", Text: "x"},
		{Type: "text", URL: "javascript:alert(1)"},
		{Type: "text", URL: "example.com"},
		{Type: "text", Text: strings.Repeat("x", 301)},
	} {
		if _, err := normalizeLicenses([]License{bad}); !errors.As(err, &inv) {
			t.Errorf("%+v: want InvalidError, got %v", bad, err)
		}
	}
}

func TestLanguages(t *testing.T) {
	in := TimelineInput{Title: "x", Lang: " DE ", Translations: map[string]TimelineText{"PT-BR": {Title: " Olá "}}}
	if err := in.normalize(); err != nil || in.Lang != "de" || in.DefaultLang != "de" || in.Translations["pt-br"].Title != "Olá" {
		t.Fatalf("got %+v, %v", in, err)
	}
	var inv InvalidError
	for _, bad := range []TimelineInput{
		{Title: "x", Lang: "english"},
		{Title: "x", Translations: map[string]TimelineText{"en": {}}},  // same as the main language
		{Title: "x", DefaultLang: "fr"},                                // not a translation
		{Title: "x", Translations: map[string]TimelineText{"x_y": {}}}, // bad code
	} {
		if err := bad.normalize(); !errors.As(err, &inv) {
			t.Errorf("%+v: want InvalidError, got %v", bad, err)
		}
	}
	img, img2 := "00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000002"
	ev := EventInput{Title: "x", EventDate: "2021-01-01", DatePrecision: "day", Translations: map[string]EventText{
		"de": {Title: " Hallo "},
		"fr": {Title: " "}, // empty: dropped
		"it": {Story: []StoryBlock{{Type: "image", ImageID: &img}}},
		"es": {ImageID: &img2},
	}}
	if err := ev.normalize(); err != nil || len(ev.Translations) != 3 || ev.Translations["de"].Title != "Hallo" {
		t.Fatalf("got %+v, %v", ev.Translations, err)
	}
	if ids := ev.imageIDs(); len(ids) != 2 {
		t.Errorf("imageIDs = %v, want the translated story image and summary image", ids)
	}
}
