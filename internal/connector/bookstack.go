package connector

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/table"
)

// bookStack reads BookStack: its books, chapters and pages over its REST
// API, as an account whose role may only use the API. The theme of the
// catalog's manifest lets that account see every page and answers may-read
// with BookStack's own permission code, which the API cannot be asked.
type bookStack struct {
	// url is the address people open it at, link its short links to a page.
	url          string
	link         *regexp.Regexp
	api, mayRead Client
}

func newBookStack(address, url, secret string) App {
	url = strings.TrimRight(url, "/")
	return &bookStack{url: url, link: regexp.MustCompile(regexp.QuoteMeta(url) + `/link/([0-9]+)\b`),
		api:     Client{Base: address, Auth: "Token cell-connector:" + secret},
		mayRead: Client{Base: address, Auth: "Bearer " + secret}}
}

// bookStackVersion moves on when the same row makes another document.
const bookStackVersion = "1"

type bookStackRow struct {
	ID          int       `json:"id"`
	Name        string    `json:"name"`
	Slug        string    `json:"slug"`
	BookSlug    string    `json:"book_slug"`
	BookID      int       `json:"book_id"`
	ChapterID   int       `json:"chapter_id"`
	Description string    `json:"description"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// bookStackPage is the most rows of a list BookStack answers at once, if it
// is not set to fewer.
const bookStackPage = 500

func (b *bookStack) List(ctx context.Context) ([]Item, error) {
	type dated struct {
		Item
		at time.Time
	}
	var all []dated
	for _, kind := range []string{"book", "chapter", "page"} {
		// By id, not by position: one deleted meanwhile would move another
		// out of the list, which then looked deleted too.
		for last := 0; ; {
			q := url.Values{"count": {fmt.Sprint(bookStackPage)}, "sort": {"+id"}, "filter[id:gt]": {fmt.Sprint(last)}}
			if kind == "page" {
				q.Set("filter[draft]", "0")
			}
			var list struct {
				Data []json.RawMessage `json:"data"`
			}
			if err := b.api.Do(ctx, http.MethodGet, "/api/"+kind+"s?"+q.Encode(), nil, &list); err != nil {
				return nil, err
			}
			for _, raw := range list.Data {
				var row bookStackRow
				if err := json.Unmarshal(raw, &row); err != nil {
					return nil, err
				}
				last = row.ID
				// The whole row: a page moves with its book's address, and
				// all of them with the app's.
				sum := sha256.Sum256(append([]byte(bookStackVersion+b.url), raw...))
				d := Document{ID: fmt.Sprint(kind, "/", row.ID), Kind: "document", Title: row.Name, Check: true, Version: hex.EncodeToString(sum[:16])}
				switch kind {
				case "book":
					d.URL = b.url + "/books/" + url.PathEscape(row.Slug)
				default:
					d.URL = b.url + "/books/" + url.PathEscape(row.BookSlug) + "/" + kind + "/" + url.PathEscape(row.Slug)
					d.Refs = []string{fmt.Sprint("book/", row.BookID)}
					if row.ChapterID != 0 {
						d.Refs = []string{fmt.Sprint("chapter/", row.ChapterID)}
					}
				}
				d.Body = row.Description
				all = append(all, dated{Item{Document: d, Partial: kind == "page"}, row.UpdatedAt})
			}
			if len(list.Data) == 0 {
				break
			}
		}
	}
	// The newest first: a first run takes a while.
	slices.SortStableFunc(all, func(a, b dated) int { return b.at.Compare(a.at) })
	items := make([]Item, len(all))
	for i, d := range all {
		items[i] = d.Item
	}
	return items, nil
}

// bookStackInclude puts another page's text, or a part of it, in a page.
var bookStackInclude = regexp.MustCompile(`\{\{@\s?([0-9]+)(#[^}]*)?\}\}`)

// bookStackBreaks is what paragraphs in a table's cell turn into.
var bookStackBreaks = regexp.MustCompile(`(?:<br />)+`)

// markdown turns a page into text that keeps its tables: an editor's table
// has no header row of its own, and paragraphs in its cells.
var markdown = converter.NewConverter(converter.WithPlugins(base.NewBasePlugin(), commonmark.NewCommonmarkPlugin(),
	table.NewTablePlugin(table.WithHeaderPromotion(true), table.WithNewlineBehavior(table.NewlineBehaviorPreserve),
		table.WithCellPaddingBehavior(table.CellPaddingBehaviorMinimal))))

func (b *bookStack) Read(ctx context.Context, d *Document) error {
	var page struct {
		// RawHTML is the page as written. The field html also holds the text
		// of pages it includes, which not everyone who reads it may read.
		RawHTML string `json:"raw_html"`
		Tags    []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"tags"`
	}
	if err := b.api.Do(ctx, http.MethodGet, "/api/pages/"+strings.TrimPrefix(d.ID, "page/"), nil, &page); err != nil {
		return err
	}
	for _, re := range []*regexp.Regexp{bookStackInclude, b.link} {
		for _, m := range re.FindAllStringSubmatch(page.RawHTML, -1) {
			if ref := "page/" + m[1]; ref != d.ID && !slices.Contains(d.Refs, ref) && len(d.Refs) < 50 {
				d.Refs = append(d.Refs, ref)
			}
		}
	}
	md, err := markdown.ConvertString(bookStackInclude.ReplaceAllString(page.RawHTML, ""), converter.WithDomain(b.url))
	if err != nil {
		return fmt.Errorf("%s: %w", d.ID, err)
	}
	md = bookStackBreaks.ReplaceAllString(md, " ")
	// Tags first: a long text is cut at its end.
	var tags []string
	for _, t := range page.Tags {
		tags = append(tags, strings.TrimSuffix(t.Name+": "+t.Value, ": "))
	}
	if d.Body = md; len(tags) > 0 {
		d.Body = "Tags: " + strings.Join(tags, ", ") + "\n\n" + md
	}
	return nil
}

func (b *bookStack) MayRead(ctx context.Context, p Person, ids []string) ([]string, error) {
	var out struct {
		IDs []string `json:"ids"`
	}
	in := map[string]any{"id": p.ID, "groups": slices.Concat([]string{}, p.Groups), "ids": slices.Concat([]string{}, ids)}
	err := b.mayRead.Do(ctx, http.MethodPost, "/cell/may-read", in, &out)
	if errors.Is(err, ErrGone) {
		// The theme that answers is not there, or not with this secret.
		err = fmt.Errorf("%w: %w", ErrRefused, err)
	}
	return out.IDs, err
}

// New is the connector part name for the app at address inside the cell and
// url for people, which it signs in to with secret.
func New(name, address, url, secret string) (App, error) {
	app := map[string]func(address, url, secret string) App{"bookstack": newBookStack}[name]
	if app == nil {
		return nil, fmt.Errorf("no connector %q", name)
	}
	return app(address, url, secret), nil
}
