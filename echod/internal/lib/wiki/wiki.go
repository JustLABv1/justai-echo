// Package wiki finds the picture Wikipedia has of something.
package wiki

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/lib/useragent"
)

var (
	client = &http.Client{Timeout: 10 * time.Second, Transport: useragent.Transport(nil)}
	// base is where a language's Wikipedia answers.
	base = func(lang string) string { return "https://" + lang + ".wikipedia.org/w/api.php" }
)

// ErrNone is an article without a picture, or no article.
var ErrNone = errors.New("no picture of it")

// Picture is where the picture of an article is, as wide as it is to be shown, and the article's title.
type Picture struct{ Title, URL string }

// Find is the picture of the article called name in a language's Wikipedia, or of the first a search for it
// finds. Only pictures under a free license are given.
func Find(ctx context.Context, lang, name string, width int) (Picture, error) {
	name = strings.TrimSpace(name)
	if len(lang) != 2 || strings.Trim(lang, "abcdefghijklmnopqrstuvwxyz") != "" {
		return Picture{}, fmt.Errorf("%q is not a language", lang)
	}
	if name == "" || len(name) > 120 {
		return Picture{}, ErrNone
	}
	for _, by := range []url.Values{{"titles": {name}}, {"generator": {"search"}, "gsrsearch": {name}, "gsrlimit": {"1"}}} {
		p, err := find(ctx, lang, by, width)
		if !errors.Is(err, ErrNone) {
			return p, err
		}
	}
	return Picture{}, ErrNone
}

func find(ctx context.Context, lang string, q url.Values, width int) (Picture, error) {
	for k, v := range map[string]string{"action": "query", "format": "json", "formatversion": "2", "redirects": "1",
		"prop": "pageimages|pageprops", "ppprop": "disambiguation", "piprop": "thumbnail", "pilicense": "free", "pithumbsize": fmt.Sprint(width)} {
		q.Set(k, v)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base(lang)+"?"+q.Encode(), nil)
	if err != nil {
		return Picture{}, err
	}
	res, err := client.Do(req)
	if err != nil {
		return Picture{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Picture{}, fmt.Errorf("wikipedia: %s", res.Status)
	}
	var out struct {
		Query struct {
			Pages []struct {
				Title     string
				Thumbnail struct{ Source string }
				Props     map[string]string `json:"pageprops"`
			}
		}
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&out); err != nil {
		return Picture{}, err
	}
	for _, p := range out.Query.Pages {
		if _, many := p.Props["disambiguation"]; !many && strings.HasPrefix(p.Thumbnail.Source, "https://") {
			return Picture{p.Title, p.Thumbnail.Source}, nil
		}
	}
	return Picture{}, ErrNone
}
