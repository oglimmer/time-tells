package timeline

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrNotFound  = errors.New("not found")
	ErrSlugTaken = errors.New("slug already taken")
)

// InvalidError is a user-facing validation message.
type InvalidError string

func (e InvalidError) Error() string { return string(e) }

var (
	slugRe    = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	nonSlugRe = regexp.MustCompile(`[^a-z0-9]+`)
	uuidRe    = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// DeriveSlug turns a title into a-z0-9 words joined by dashes.
func DeriveSlug(title string) string {
	return strings.Trim(nonSlugRe.ReplaceAllString(strings.ToLower(title), "-"), "-")
}

type TimelineInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Slug        string `json:"slug"`
	Public      *bool  `json:"public"` // nil: true on create, unchanged on update
}

func (in *TimelineInput) normalize() error {
	in.Title = strings.TrimSpace(in.Title)
	in.Slug = strings.TrimSpace(in.Slug)
	if in.Title == "" {
		return InvalidError("title is required")
	}
	if in.Slug == "" {
		in.Slug = DeriveSlug(in.Title)
	}
	if !slugRe.MatchString(in.Slug) {
		return InvalidError("slug may only contain a-z, 0-9 and single dashes between words")
	}
	return nil
}

type EventInput struct {
	Title         string       `json:"title"`
	EventDate     string       `json:"eventDate"`
	DatePrecision string       `json:"datePrecision"`
	Body          string       `json:"body"`
	ImageID       *string      `json:"imageId"`
	Story         []StoryBlock `json:"story"`
	Licenses      []License    `json:"licenses"`
}

// License credits the event's text or images; text and url are both optional, but not both empty.
type License struct {
	Type string `json:"type" jsonschema:"text or image: what the reference covers"`
	Text string `json:"text,omitempty" jsonschema:"optional license or credit text, e.g. CC BY-SA 4.0, Wikimedia Commons (max 300 chars)"`
	URL  string `json:"url,omitempty" jsonschema:"optional http(s) link to the license or source"`
}

// StoryBlock is one paragraph or image of an event's full story.
// Pointers + omitempty so text blocks carry only text and image blocks only imageId/caption.
type StoryBlock struct {
	Type    string  `json:"type"`
	Text    *string `json:"text,omitempty"`
	ImageID *string `json:"imageId,omitempty"`
	Caption *string `json:"caption,omitempty"`
}

const (
	maxStoryBlocks  = 50
	maxStoryText    = 20000
	maxStoryCaption = 300
)

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func normalizeStory(in []StoryBlock) ([]StoryBlock, error) {
	if len(in) > maxStoryBlocks {
		return nil, InvalidError("a story can have at most 50 blocks")
	}
	out := []StoryBlock{}
	for _, b := range in {
		switch b.Type {
		case "text":
			t := strings.TrimSpace(deref(b.Text))
			if t == "" {
				continue
			}
			if utf8.RuneCountInString(t) > maxStoryText {
				return nil, InvalidError("a story text block can have at most 20000 characters")
			}
			out = append(out, StoryBlock{Type: "text", Text: &t})
		case "image":
			id, c := deref(b.ImageID), strings.TrimSpace(deref(b.Caption))
			if !ValidID(id) {
				return nil, InvalidError("unknown image")
			}
			if utf8.RuneCountInString(c) > maxStoryCaption {
				return nil, InvalidError("an image caption can have at most 300 characters")
			}
			out = append(out, StoryBlock{Type: "image", ImageID: &id, Caption: &c})
		default:
			return nil, InvalidError("story block type must be text or image")
		}
	}
	return out, nil
}

const (
	maxLicenses    = 20
	maxLicenseText = 300
	maxLicenseURL  = 2000
)

func normalizeLicenses(in []License) ([]License, error) {
	if len(in) > maxLicenses {
		return nil, InvalidError("an event can have at most 20 license references")
	}
	out := []License{}
	for _, l := range in {
		if l.Type != "text" && l.Type != "image" {
			return nil, InvalidError("license type must be text or image")
		}
		l.Text, l.URL = strings.TrimSpace(l.Text), strings.TrimSpace(l.URL)
		if l.Text == "" && l.URL == "" {
			continue
		}
		if utf8.RuneCountInString(l.Text) > maxLicenseText {
			return nil, InvalidError("a license text can have at most 300 characters")
		}
		if l.URL != "" {
			// the URL becomes a link href, so only http(s) may pass (no javascript: and the like)
			u, err := url.Parse(l.URL)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(l.URL) > maxLicenseURL {
				return nil, InvalidError("a license URL must be an http(s) link")
			}
		}
		out = append(out, l)
	}
	return out, nil
}

// imageIDs lists every image the event references (summary + story).
func (in *EventInput) imageIDs() []string {
	var ids []string
	if in.ImageID != nil {
		ids = append(ids, *in.ImageID)
	}
	for _, b := range in.Story {
		if b.ImageID != nil {
			ids = append(ids, *b.ImageID)
		}
	}
	return ids
}

func (in *EventInput) normalize() error {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return InvalidError("title is required")
	}
	if _, err := time.Parse(time.DateOnly, in.EventDate); err != nil {
		return InvalidError("eventDate must be YYYY-MM-DD")
	}
	switch in.DatePrecision {
	case "year", "month", "day":
	default:
		return InvalidError("datePrecision must be year, month or day")
	}
	if in.ImageID != nil && *in.ImageID == "" {
		in.ImageID = nil
	}
	if in.ImageID != nil && !ValidID(*in.ImageID) {
		return InvalidError("unknown image")
	}
	story, err := normalizeStory(in.Story)
	if err != nil {
		return err
	}
	in.Story = story
	licenses, err := normalizeLicenses(in.Licenses)
	if err != nil {
		return err
	}
	in.Licenses = licenses
	return nil
}

// ValidID reports whether s is a UUID; anything else can never match a row.
func ValidID(s string) bool { return uuidRe.MatchString(s) }
