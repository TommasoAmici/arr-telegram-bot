package imdb

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLookupTellsMoviesFromShows(t *testing.T) {
	for _, c := range []struct {
		url     string
		id      string
		isMovie bool
	}{
		{"https://www.imdb.com/title/tt0111161/", "tt0111161", true},
		{"https://www.imdb.com/title/tt0944947/", "tt0944947", false},
		// A mini series is a show.
		{"https://www.imdb.com/title/tt10048342/?ref_=hm_tpks_t_6_pd_tp1_pbr_ic", "tt10048342", false},
		// An older kind of answer for the same things.
		{"https://imdb.com/title/tt5491994", "tt5491994", false},
		{"https://www.imdb.com/title/tt0000001/", "tt0000001", true},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if want := "/suggestion/t/" + c.id + ".json"; r.URL.Path != want {
				t.Errorf("asked %q, want %q", r.URL.Path, want)
			}
			w.Write([]byte(kinds[c.id]))
		}))
		swapped(t, srv.URL)

		entity, err := LookupIMDB(c.url)
		if err != nil {
			t.Errorf("LookupIMDB(%q): %v", c.url, err)
			srv.Close()
			continue
		}
		if entity.ID != c.id || entity.IsMovie != c.isMovie {
			t.Errorf("LookupIMDB(%q) = %+v, want id %s isMovie %v", c.url, entity, c.id, c.isMovie)
		}
		srv.Close()
	}
}

func TestLookupIgnoresIDsIMDBGuesses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// What IMDb answers for a title it does not know: its best guess.
		w.Write([]byte(`{"d":[{"id":"tt0072564","l":"Space: 1999","q":"TV series","qid":"tvSeries"}]}`))
	}))
	defer srv.Close()
	swapped(t, srv.URL)

	if entity, err := LookupIMDB("https://www.imdb.com/title/tt9999999999/"); err == nil {
		t.Errorf("LookupIMDB of an unknown id = %+v, want an error", entity)
	}
}

func TestLookupRefusesOtherPages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("asked IMDb about a page that is not a title")
	}))
	defer srv.Close()
	swapped(t, srv.URL)

	if _, err := LookupIMDB("https://www.imdb.com/name/nm0000123/"); err != ErrNoIMDBId {
		t.Errorf("a name page gave %v, want ErrNoIMDBId", err)
	}
	if _, err := LookupIMDB("https://example.com/title/tt0111161/"); err != ErrNotIMDBUrl {
		t.Errorf("another site gave %v, want ErrNotIMDBUrl", err)
	}
}

func TestLookupReportsAFailingIMDb(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	swapped(t, srv.URL)

	if _, err := LookupIMDB("https://www.imdb.com/title/tt0111161/"); err == nil {
		t.Error("LookupIMDB worked while IMDb answered 500, want an error")
	}
}

// kinds are the answers IMDb gives for the ids the tests ask about.
var kinds = map[string]string{
	"tt0111161":  `{"d":[{"id":"tt0111161","l":"The Shawshank Redemption","q":"feature","qid":"movie"},{"id":"tt0121250","l":"Shawshank","qid":"movie"}]}`,
	"tt0944947":  `{"d":[{"id":"tt0944947","l":"Game of Thrones","q":"TV series","qid":"tvSeries"}]}`,
	"tt10048342": `{"d":[{"id":"tt10048342","l":"The Queen's Gambit","q":"TV mini-series","qid":"tvMiniSeries"}]}`,
	"tt5491994":  `{"d":[{"id":"tt5491994","l":"Planet Earth II","q":"TV mini-series","qid":"tvMiniSeries"}]}`,
	"tt0000001":  `{"d":[{"id":"tt0000001","l":"Carmencita","q":"short","qid":"short"}]}`,
}

// swapped points the package at srv for the rest of the test.
func swapped(t *testing.T, url string) {
	t.Helper()
	was := suggestionURL
	suggestionURL = url + "/suggestion/t/"
	t.Cleanup(func() { suggestionURL = was })
}
