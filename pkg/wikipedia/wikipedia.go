// Package wikipedia finds the Wikidata item behind a Wikipedia link.
package wikipedia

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

var ErrNotWikipediaUrl = errors.New("url is not from wikipedia")
var ErrNoPage = errors.New("wikipedia has no such page")
var ErrNoWikidataItem = errors.New("wikipedia page has no wikidata item")

// apiURL is the Action API of one Wikipedia language.
var apiURL = func(language string) string {
	return "https://" + language + ".wikipedia.org/w/api.php"
}

// WikidataID returns the Wikidata item of the page a Wikipedia link points
// at, such as Q172241. Redirects are followed, so an old title works too.
func WikidataID(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	language, ok := languageOf(u.Hostname())
	if !ok {
		return "", ErrNotWikipediaUrl
	}
	title := titleOf(u)
	if title == "" {
		return "", ErrNotWikipediaUrl
	}
	return itemOf(language, title)
}

// itemOf asks a Wikipedia language for the item of one page.
func itemOf(language, title string) (string, error) {
	query := url.Values{
		"action":        {"query"},
		"format":        {"json"},
		"formatversion": {"2"},
		"redirects":     {"1"},
		"prop":          {"pageprops"},
		"ppprop":        {"wikibase_item"},
		"titles":        {title},
	}
	req, err := http.NewRequest("GET", apiURL(language)+"?"+query.Encode(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "arr-telegram-bot (https://github.com/tommasoamici/arr-telegram-bot)")

	client := http.Client{Timeout: 10 * time.Second}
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
		return "", fmt.Errorf("wikipedia answered %s", resp.Status)
	}
	var answer struct {
		Query struct {
			Pages []struct {
				Title     string `json:"title"`
				Missing   bool   `json:"missing"`
				PageProps struct {
					WikidataItem string `json:"wikibase_item"`
				} `json:"pageprops"`
			} `json:"pages"`
		} `json:"query"`
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		return "", fmt.Errorf("wikipedia sent an odd answer: %w", err)
	}
	if len(answer.Query.Pages) == 0 || answer.Query.Pages[0].Missing {
		return "", ErrNoPage
	}
	// Pages such as a list of episodes have no item of their own.
	item := answer.Query.Pages[0].PageProps.WikidataItem
	if item == "" {
		return "", ErrNoWikidataItem
	}
	return item, nil
}

// languageOf reads the language out of a Wikipedia host, such as en out of
// en.wikipedia.org and it out of it.m.wikipedia.org.
func languageOf(hostname string) (string, bool) {
	host := strings.ToLower(hostname)
	language, ok := strings.CutSuffix(host, ".wikipedia.org")
	if !ok {
		return "", false
	}
	language = strings.TrimSuffix(language, ".m")
	if language == "" || language == "www" || len(language) > 15 {
		return "", false
	}
	if strings.Trim(language, "abcdefghijklmnopqrstuvwxyz-") != "" {
		return "", false
	}
	return language, true
}

// titleOf reads the page title out of a Wikipedia address, such as
// The_Shawshank_Redemption out of /wiki/The_Shawshank_Redemption.
func titleOf(u *url.URL) string {
	if title, ok := strings.CutPrefix(u.Path, "/wiki/"); ok {
		return strings.TrimSpace(title)
	}
	// Old links and some tools spell the title out in the query.
	return strings.TrimSpace(u.Query().Get("title"))
}
