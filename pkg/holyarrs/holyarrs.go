// Package holyarrs asks a HolyArrs server for titles through its JSON API.
package holyarrs

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client posts asks to a HolyArrs server.
type Client struct {
	key  string
	asks string
	http *http.Client
}

// Error is a refusal from HolyArrs: the status it answered with and the
// plain-words message it gave.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("holyarrs answered %d: %s", e.Status, e.Message)
}

// New makes a client for the HolyArrs server at host, such as
// http://server:6262, with the API key to send as its X-Api-Key.
func New(host, key string) (*Client, error) {
	if key == "" {
		return nil, fmt.Errorf("an API key is needed")
	}
	u, err := url.Parse(strings.TrimSpace(host))
	if err != nil {
		return nil, err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("host must start with http:// or https://, got %q", host)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("host has no address, got %q", host)
	}
	u.Path = strings.TrimSuffix(u.Path, "/") + "/api/v1/asks"
	u.RawQuery, u.Fragment = "", ""
	return &Client{
		key:  key,
		asks: u.String(),
		http: &http.Client{Timeout: 15 * time.Second},
	}, nil
}

// AskMovie asks for a movie by the TMDB id HolyArrs knows it by.
func (c *Client) AskMovie(ctx context.Context, tmdbID string) error {
	return c.ask(ctx, ask{ID: "tmdb:" + tmdbID, Kind: "movie"})
}

// AskShow asks for a whole show by its IMDb id.
func (c *Client) AskShow(ctx context.Context, imdbID string) error {
	return c.ask(ctx, ask{ID: "imdb:" + imdbID, Kind: "show"})
}

// ask is the body POST /api/v1/asks takes. Seasons are left out on
// purpose: no seasons means the whole show.
type ask struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}

func (c *Client) ask(ctx context.Context, a ask) error {
	body, err := json.Marshal(a)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.asks, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Api-Key", c.key)

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	// 201 is a new ask, 200 one that joined an open ask.
	if resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusOK {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return err
	}
	message := strings.TrimSpace(string(raw))
	var refusal struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(raw, &refusal) == nil && refusal.Error != "" {
		message = refusal.Error
	}
	return &Error{Status: resp.StatusCode, Message: message}
}
