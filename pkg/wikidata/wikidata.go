// Package wikidata reads the TMDB and IMDb ids of Wikidata items.
package wikidata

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
)

var endpoint = "https://query.wikidata.org/sparql"

// errNoAnswer says a query ran fine and bound nothing: the item has no such
// id.
var errNoAnswer = errors.New("wikidata has no answer")

// movieQuery asks for the TMDb movie id (P4947) of the item whose IMDb id
// (P345) is the one given.
const movieQuery = `SELECT ?tmdb WHERE { ?movie wdt:P345 "%s"; wdt:P4947 ?tmdb } LIMIT 1`

// imdbQuery asks for the IMDb id (P345) of the item given.
const imdbQuery = `SELECT ?imdb WHERE { wd:%s wdt:P345 ?imdb } LIMIT 1`

// TMDBMovieID returns the TMDB id Wikidata has for the movie with this
// IMDb id, such as tt0111161.
func TMDBMovieID(ctx context.Context, imdbID string) (string, error) {
	if !isIMDbID(imdbID) {
		return "", fmt.Errorf("%q is not an imdb id", imdbID)
	}
	tmdbID, err := answer(ctx, fmt.Sprintf(movieQuery, imdbID))
	if errors.Is(err, errNoAnswer) {
		return "", fmt.Errorf("wikidata has no TMDB id for %s", imdbID)
	}
	return tmdbID, err
}

// IMDbID returns the IMDb id Wikidata has for the item qid, such as Q172241.
func IMDbID(ctx context.Context, qid string) (string, error) {
	if !isQID(qid) {
		return "", fmt.Errorf("%q is not a wikidata item", qid)
	}
	imdbID, err := answer(ctx, fmt.Sprintf(imdbQuery, qid))
	if errors.Is(err, errNoAnswer) {
		return "", fmt.Errorf("wikidata has no IMDb id for %s", qid)
	}
	return imdbID, err
}

// answer runs one query and returns the first value it binds.
func answer(ctx context.Context, query string) (string, error) {
	values := url.Values{"query": {query}, "format": {"json"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+values.Encode(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/sparql-results+json")
	req.Header.Set("User-Agent", "arr-telegram-bot (https://github.com/tommasoamici/arr-telegram-bot)")

	client := http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return "", fmt.Errorf("wikidata answered %s", resp.Status)
	}
	var result struct {
		Results struct {
			Bindings []map[string]struct {
				Value string `json:"value"`
			} `json:"bindings"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("wikidata sent an odd answer: %w", err)
	}
	for _, binding := range result.Results.Bindings {
		for _, value := range binding {
			if value.Value != "" {
				return value.Value, nil
			}
		}
	}
	return "", errNoAnswer
}

// isIMDbID says whether id looks like the tt ids IMDb hands out.
func isIMDbID(id string) bool {
	digits, ok := strings.CutPrefix(id, "tt")
	if !ok || digits == "" || len(digits) > 12 {
		return false
	}
	return strings.Trim(digits, "0123456789") == ""
}

// isQID says whether id looks like a Wikidata item, such as Q172241.
func isQID(id string) bool {
	digits, ok := strings.CutPrefix(id, "Q")
	if !ok || digits == "" || len(digits) > 12 {
		return false
	}
	return strings.Trim(digits, "0123456789") == ""
}
