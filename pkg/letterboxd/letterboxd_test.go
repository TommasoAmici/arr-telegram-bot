package letterboxd

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// filmPage is the details line of a real film page: the "More at IMDb" link
// sits in it.
const filmPage = `<p class="text-link text-footer"> 142&nbsp;mins &nbsp; More at
<a href="http://www.imdb.com/title/tt0111161/maindetails" class="micro-button track-event" data-track-action="IMDb" target="_blank" >IMDb</a>
<a href="https://www.themoviedb.org/movie/278/" class="micro-button track-event" data-track-action="TMDB" target="_blank" >TMDB</a></p>`

func TestIMDbIDRefusesOtherSites(t *testing.T) {
	for _, rawURL := range []string{
		"https://www.imdb.com/title/tt0111161/",
		"https://example.com/film/the-shawshank-redemption/",
	} {
		if id, err := IMDbID(rawURL); err != ErrNotLetterboxdUrl {
			t.Errorf("IMDbID(%q) = %q, %v, want ErrNotLetterboxdUrl", rawURL, id, err)
		}
	}
}

func TestFilmIMDbIDReadsTheIMDbLink(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/film/the-shawshank-redemption/" {
			t.Errorf("asked for %q", r.URL.Path)
		}
		w.Write([]byte(filmPage))
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL + "/film/the-shawshank-redemption/")
	id, err := filmIMDbID(u)
	if err != nil {
		t.Fatalf("filmIMDbID: %v", err)
	}
	if id != "tt0111161" {
		t.Errorf("id %q, want tt0111161", id)
	}
}

func TestFilmIMDbIDFollowsAShortLink(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/1jM" {
			http.Redirect(w, r, "/film/my-wifes-boyfriends/", http.StatusMovedPermanently)
			return
		}
		w.Write([]byte(filmPage))
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL + "/1jM")
	id, err := filmIMDbID(u)
	if err != nil {
		t.Fatalf("filmIMDbID: %v", err)
	}
	if id != "tt0111161" {
		t.Errorf("id %q, want tt0111161", id)
	}
}

func TestFilmIMDbIDRefusesPagesThatAreNotFilms(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A list page shows posters, never a title's own IMDb link.
		w.Write([]byte(`<a href="/film/the-shawshank-redemption/">poster</a>`))
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL + "/films/popular/")
	if _, err := filmIMDbID(u); err != ErrNotAFilm {
		t.Errorf("a list page gave %v, want ErrNotAFilm", err)
	}
}

func TestFilmIMDbIDReportsAFilmWithNoIMDbLink(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<p>no links here</p>`))
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL + "/film/some-obscure-film/")
	if _, err := filmIMDbID(u); err != ErrNoIMDbId {
		t.Errorf("a page with no IMDb link gave %v, want ErrNoIMDbId", err)
	}
}

func TestFilmIMDbIDReportsAFailingLetterboxd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL + "/film/the-shawshank-redemption/")
	if _, err := filmIMDbID(u); err == nil {
		t.Error("filmIMDbID worked while Letterboxd answered 403, want an error")
	}
}
