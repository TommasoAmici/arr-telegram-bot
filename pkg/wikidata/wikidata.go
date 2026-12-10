// Package wikidata maps IMDb ids to the TMDB ids HolyArrs asks movies by.
package wikidata

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var endpoint = "https://query.wikidata.org/sparql"

// movieQuery asks for the TMDb movie id (P4947) of the item whose IMDb id
// (P345) is the one given.
const movieQuery = `SELECT ?tmdb WHERE { ?movie wdt:P345 "%s"; wdt:P4947 ?tmdb } LIMIT 1`

// TMDBMovieID returns the TMDB id Wikidata has for the movie with this
// IMDb id, such as tt0111161.
func TMDBMovieID(ctx context.Context, imdbID string) (string, error) {
	if !isIMDbID(imdbID) {
		return "", fmt.Errorf("%q is not an imdb id", imdbID)
	}
	query := url.Values{"query": {fmt.Sprintf(movieQuery, imdbID)}, "format": {"json"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+query.Encode(), nil)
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
	var answer struct {
		Results struct {
			Bindings []struct {
				Tmdb struct {
					Value string `json:"value"`
				} `json:"tmdb"`
			} `json:"bindings"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		return "", fmt.Errorf("wikidata sent an odd answer: %w", err)
	}
	if len(answer.Results.Bindings) == 0 || answer.Results.Bindings[0].Tmdb.Value == "" {
		return "", fmt.Errorf("wikidata has no TMDB id for %s", imdbID)
	}
	return answer.Results.Bindings[0].Tmdb.Value, nil
}

// isIMDbID says whether id looks like the tt ids IMDb hands out.
func isIMDbID(id string) bool {
	digits, ok := strings.CutPrefix(id, "tt")
	if !ok || digits == "" || len(digits) > 12 {
		return false
	}
	return strings.Trim(digits, "0123456789") == ""
}
