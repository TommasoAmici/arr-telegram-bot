package wikidata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTMDBMovieID(t *testing.T) {
	var gotQuery, gotUserAgent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery, gotUserAgent = r.URL.Query().Get("query"), r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/sparql-results+json")
		w.Write([]byte(`{"results":{"bindings":[{"tmdb":{"type":"literal","value":"278"}}]}}`))
	}))
	defer srv.Close()
	swapped(t, srv.URL)

	id, err := TMDBMovieID(context.Background(), "tt0111161")
	if err != nil {
		t.Fatalf("TMDBMovieID: %v", err)
	}
	if id != "278" {
		t.Errorf("id %q, want 278", id)
	}
	if !strings.Contains(gotQuery, `wdt:P345 "tt0111161"`) || !strings.Contains(gotQuery, "wdt:P4947") {
		t.Errorf("query %q, want the imdb id looked up by its TMDB movie id", gotQuery)
	}
	if gotUserAgent == "" {
		t.Error("no User-Agent sent; Wikidata answers 403 without one")
	}
}

func TestTMDBMovieIDWithoutAnAnswer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"results":{"bindings":[]}}`))
	}))
	defer srv.Close()
	swapped(t, srv.URL)

	if _, err := TMDBMovieID(context.Background(), "tt0111161"); err == nil {
		t.Error("TMDBMovieID worked, want an error saying Wikidata has no TMDB id")
	}
}

func TestTMDBMovieIDRefusesAnOddID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("asked Wikidata about a bad id")
	}))
	defer srv.Close()
	swapped(t, srv.URL)

	for _, id := range []string{"", "tt", "278", "tt0111161x", "tt0111161\"}", "imdb:tt0111161"} {
		if _, err := TMDBMovieID(context.Background(), id); err == nil {
			t.Errorf("TMDBMovieID(%q) worked, want an error", id)
		}
	}
}

// swapped points the package at srv for the rest of the test.
func swapped(t *testing.T, url string) {
	t.Helper()
	was := endpoint
	endpoint = url
	t.Cleanup(func() { endpoint = was })
}
