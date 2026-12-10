package holyarrs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewRejectsBadHostAndMissingKey(t *testing.T) {
	for _, c := range []struct{ host, key string }{
		{host: "server:6262", key: "key"},
		{host: "", key: "key"},
		{host: "http://server:6262", key: ""},
	} {
		if _, err := New(c.host, c.key); err == nil {
			t.Errorf("New(%q, %q) worked, want an error", c.host, c.key)
		}
	}
}

func TestAskPostsTheAskToHolyArrs(t *testing.T) {
	var gotPath, gotKey, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotKey = r.URL.Path, r.Header.Get("X-Api-Key")
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("odd ask body: %v", err)
		}
		raw, _ := json.Marshal(body)
		gotBody = string(raw)
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	// A URL base, as HolyArrs asks people to set, stays in front of /api/v1.
	c, err := New(srv.URL+"/holyarrs/", "hak_key")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := c.AskMovie(context.Background(), "278"); err != nil {
		t.Fatalf("AskMovie: %v", err)
	}
	if gotPath != "/holyarrs/api/v1/asks" || gotKey != "hak_key" {
		t.Errorf("asked %q with key %q, want /holyarrs/api/v1/asks and hak_key", gotPath, gotKey)
	}
	if want := `{"id":"tmdb:278","kind":"movie"}`; gotBody != want {
		t.Errorf("ask body %s, want %s", gotBody, want)
	}

	if err := c.AskShow(context.Background(), "tt0944947"); err != nil {
		t.Fatalf("AskShow: %v", err)
	}
	if want := `{"id":"imdb:tt0944947","kind":"show"}`; gotBody != want {
		t.Errorf("ask body %s, want %s", gotBody, want)
	}
}

func TestAskJoiningAnOpenAskIsNotAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"joined":true,"already":false}`))
	}))
	defer srv.Close()

	c, err := New(srv.URL, "key")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := c.AskShow(context.Background(), "tt0944947"); err != nil {
		t.Errorf("AskShow: %v, want no error", err)
	}
}

func TestAskReportsWhatHolyArrsSaid(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		w.Write([]byte(`{"error":"this movie has already been added to the HolyArrs Library"}`))
	}))
	defer srv.Close()

	c, err := New(srv.URL, "key")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	err = c.AskMovie(context.Background(), "278")
	refusal, ok := err.(*Error)
	if !ok {
		t.Fatalf("AskMovie: %v, want a *Error", err)
	}
	if refusal.Status != http.StatusConflict || refusal.Message == "" {
		t.Errorf("refusal %+v, want status 409 and the message HolyArrs sent", refusal)
	}
}
