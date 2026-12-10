// Package letterboxd finds the IMDb id behind a Letterboxd film link.
package letterboxd

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var ErrNotLetterboxdUrl = errors.New("url is not from letterboxd")
var ErrNotAFilm = errors.New("letterboxd link is not a film")
var ErrNoIMDbId = errors.New("letterboxd page has no imdb id")

// imdbLink is the "More at IMDb" link in a film page's details.
var imdbLink = regexp.MustCompile(`(?i)imdb\.com/title/(tt[0-9]+)`)

// IMDbID returns the IMDb id of the film a Letterboxd link points at. Short
// boxd.it links are followed to the film page they stand for.
func IMDbID(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	// A list, a review or a person's page holds no film of its own, so only
	// film pages and the short links to them are read.
	switch strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") {
	case "letterboxd.com", "boxd.it":
		return filmIMDbID(u)
	default:
		return "", ErrNotLetterboxdUrl
	}
}

// filmIMDbID fetches the page u points at and reads the IMDb id it links to.
func filmIMDbID(u *url.URL) (string, error) {
	client := http.Client{
		Timeout: 10 * time.Second,
	}
	req, err := http.NewRequest("GET", u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:135.0) Gecko/20100101 Firefox/135.0")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.5")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return "", fmt.Errorf("HTTP request failed with status: %s", resp.Status)
	}
	// Where a short link landed says whether it stands for a film at all.
	if !strings.Contains(resp.Request.URL.Path, "/film/") {
		return "", ErrNotAFilm
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}
	if match := imdbLink.FindSubmatch(body); match != nil {
		return string(match[1]), nil
	}
	return "", ErrNoIMDbId
}
