package wiki

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFind(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case q.Get("titles") == "Eiffelturm":
			w.Write([]byte(`{"query":{"pages":[{"title":"Eiffelturm","thumbnail":{"source":"https://upload.example/a.jpg","width":800}}]}}`))
		case q.Get("titles") == "Merkur":
			w.Write([]byte(`{"query":{"pages":[{"title":"Merkur","pageprops":{"disambiguation":""},"thumbnail":{"source":"https://upload.example/no.jpg"}}]}}`))
		case q.Get("gsrsearch") == "Merkur":
			w.Write([]byte(`{"query":{"pages":[{"title":"Merkur (Planet)","thumbnail":{"source":"https://upload.example/b.jpg"}}]}}`))
		case q.Get("titles") == "Kaputt":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.Write([]byte(`{"batchcomplete":true}`))
		}
	}))
	defer srv.Close()
	was := base
	base = func(string) string { return srv.URL }
	defer func() { base = was }()
	for name, want := range map[string]string{"Eiffelturm": "https://upload.example/a.jpg", "Merkur": "https://upload.example/b.jpg"} {
		if p, err := Find(context.Background(), "de", name, 800); err != nil || p.URL != want {
			t.Errorf("%s: %+v (%v)", name, p, err)
		}
	}
	if _, err := Find(context.Background(), "de", "Xyzzy", 800); !errors.Is(err, ErrNone) {
		t.Errorf("nothing there: %v", err)
	}
	if _, err := Find(context.Background(), "de", "Kaputt", 800); err == nil || errors.Is(err, ErrNone) {
		t.Errorf("a server in trouble: %v", err)
	}
	if _, err := Find(context.Background(), "de.evil/", "Eiffelturm", 800); err == nil {
		t.Error("a language that is none")
	}
}
