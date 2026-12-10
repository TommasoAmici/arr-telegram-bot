package imdb

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var ErrNotIMDBUrl = errors.New("url is not from imdb")
var ErrNoIMDBId = errors.New("imdb url has no id")

// suggestionURL is IMDb's own search backend, the one its search box asks.
// It answers JSON with one entry per title: the id and the kind of title.
var suggestionURL = "https://v2.sg.media-imdb.com/suggestion/t/"

// showKinds are the kinds of title that belong in Sonarr. Every other kind,
// a feature film included, is a movie for Radarr.
var showKinds = map[string]bool{
	"tvSeries":     true,
	"tvMiniSeries": true,
}

// IDFromURL returns the IMDb id an IMDb address holds, such as tt0111161.
func IDFromURL(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	if u.Hostname() != "imdb.com" && u.Hostname() != "www.imdb.com" {
		return "", ErrNotIMDBUrl
	}
	for _, part := range strings.Split(rawURL, "/") {
		if strings.HasPrefix(part, "tt") {
			return part, nil
		}
	}
	return "", ErrNoIMDBId
}

type IMDBEntity struct {
	ID      string
	IsMovie bool
}

func LookupIMDB(rawURL string) (*IMDBEntity, error) {
	id, err := IDFromURL(rawURL)
	if err != nil {
		return nil, err
	}
	return LookupID(id)
}

// LookupID tells a movie from a show for an IMDb id, such as tt10048342.
func LookupID(id string) (*IMDBEntity, error) {
	kind, err := kindOf(id)
	if err != nil {
		return nil, err
	}
	// A mini series is a show too: it airs on television, and Sonarr has it.
	return &IMDBEntity{ID: id, IsMovie: !showKinds[kind]}, nil
}

// kindOf returns the kind IMDb files a title under, such as movie, short or
// tvMiniSeries.
func kindOf(id string) (string, error) {
	client := http.Client{
		Timeout: 10 * time.Second,
	}
	req, err := http.NewRequest("GET", suggestionURL+id+".json", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:135.0) Gecko/20100101 Firefox/135.0")
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return "", fmt.Errorf("HTTP request failed with status: %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	var answer struct {
		Titles []struct {
			ID   string `json:"id"`
			Kind string `json:"qid"`
		} `json:"d"`
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		return "", err
	}
	// An id IMDb does not know still gets its best guess back, so only the
	// title asked for counts.
	for _, title := range answer.Titles {
		if title.ID == id {
			return title.Kind, nil
		}
	}
	return "", fmt.Errorf("imdb knows no title %s", id)
}
