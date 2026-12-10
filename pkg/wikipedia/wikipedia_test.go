package wikipedia

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWikidataIDRefusesOtherSites(t *testing.T) {
	for _, rawURL := range []string{
		"https://www.imdb.com/title/tt0111161/",
		"https://letterboxd.com/film/the-shawshank-redemption/",
		"https://en.wiktionary.org/wiki/film",
		"https://www.wikipedia.org/",
		"https://en.wikipedia.org/w/index.php",
	} {
		if item, err := WikidataID(rawURL); err != ErrNotWikipediaUrl {
			t.Errorf("WikidataID(%q) = %q, %v, want ErrNotWikipediaUrl", rawURL, item, err)
		}
	}
}

func TestWikidataIDReadsTheItem(t *testing.T) {
	for _, c := range []struct {
		url      string
		language string
		title    string
	}{
		{"https://en.wikipedia.org/wiki/The_Shawshank_Redemption", "en", "The_Shawshank_Redemption"},
		{"https://it.m.wikipedia.org/wiki/Le_ali_della_libert%C3%A0", "it", "Le_ali_della_libertà"},
		// An old title still lands on the film.
		{"https://en.wikipedia.org/wiki/Shawshank_Redemption", "en", "Shawshank_Redemption"},
		{"https://en.wikipedia.org/w/index.php?title=The_Shawshank_Redemption", "en", "The_Shawshank_Redemption"},
	} {
		var gotLanguage, gotTitle string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotLanguage, gotTitle = c.language, r.URL.Query().Get("titles")
			if r.URL.Query().Get("redirects") != "1" || r.URL.Query().Get("ppprop") != "wikibase_item" {
				t.Errorf("asked %q, want redirects and the wikibase item", r.URL.RawQuery)
			}
			w.Write([]byte(`{"query":{"pages":[{"title":"The Shawshank Redemption","pageprops":{"wikibase_item":"Q172241"}}]}}`))
		}))
		swapped(t, srv.URL)

		item, err := WikidataID(c.url)
		srv.Close()
		if err != nil {
			t.Errorf("WikidataID(%q): %v", c.url, err)
			continue
		}
		if item != "Q172241" || gotLanguage != c.language || gotTitle != c.title {
			t.Errorf("WikidataID(%q) = %q, asked %s for %q, want Q172241, %s and %q",
				c.url, item, gotLanguage, gotTitle, c.language, c.title)
		}
	}
}

func TestWikidataIDReportsAPageWithoutAnItem(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"query":{"pages":[{"title":"Some list","pageprops":{}}]}}`))
	}))
	defer srv.Close()
	swapped(t, srv.URL)

	if _, err := WikidataID("https://en.wikipedia.org/wiki/Some_list"); err != ErrNoWikidataItem {
		t.Errorf("a page with no item gave %v, want ErrNoWikidataItem", err)
	}
}

func TestWikidataIDReportsAMissingPage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"query":{"pages":[{"title":"Nope","missing":true}]}}`))
	}))
	defer srv.Close()
	swapped(t, srv.URL)

	if _, err := WikidataID("https://en.wikipedia.org/wiki/Nope"); err != ErrNoPage {
		t.Errorf("a missing page gave %v, want ErrNoPage", err)
	}
}

func TestWikidataIDReportsAFailingWikipedia(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	swapped(t, srv.URL)

	if _, err := WikidataID("https://en.wikipedia.org/wiki/The_Shawshank_Redemption"); err == nil {
		t.Error("WikidataID worked while Wikipedia answered 502, want an error")
	}
}

// swapped points the package at srv for the rest of the test.
func swapped(t *testing.T, url string) {
	t.Helper()
	was := apiURL
	apiURL = func(string) string { return url }
	t.Cleanup(func() { apiURL = was })
}
