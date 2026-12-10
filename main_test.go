package main

import (
	"context"
	"errors"
	"testing"

	"github.com/tommasoamici/arr-telegram-bot/pkg/imdb"
)

// radarrEnv and sonarrEnv are the variables of an app that is fully set up.
var (
	radarrEnv = map[string]string{
		"RADARR_HOST":               "http://radarr:7878",
		"RADARR_TOKEN":              "token",
		"RADARR_ROOT":               "/movies",
		"RADARR_QUALITY_PROFILE_ID": "1",
	}
	sonarrEnv = map[string]string{
		"SONARR_HOST":               "http://sonarr:8989",
		"SONARR_TOKEN":              "token",
		"SONARR_ROOT":               "/tv",
		"SONARR_QUALITY_PROFILE_ID": "2",
	}
	holyArrsEnv = map[string]string{
		"HOLYARRS_HOST":    "http://holyarrs:6262",
		"HOLYARRS_API_KEY": "hak_key",
	}
)

func TestInitConfigSetsUpOnlyTheAppsThatAreFilledIn(t *testing.T) {
	for _, c := range []struct {
		name string
		env  []map[string]string
		want []string
	}{
		{name: "nothing", env: nil, want: nil},
		{name: "holyarrs", env: []map[string]string{holyArrsEnv}, want: []string{"holyarrs"}},
		{name: "radarr", env: []map[string]string{radarrEnv}, want: []string{"radarr"}},
		{name: "sonarr", env: []map[string]string{sonarrEnv}, want: []string{"sonarr"}},
		{name: "all three", env: []map[string]string{holyArrsEnv, radarrEnv, sonarrEnv}, want: []string{"holyarrs", "radarr", "sonarr"}},
		// Half an app is left out rather than stopping the bot.
		{name: "holyarrs without a key", env: []map[string]string{{"HOLYARRS_HOST": "http://holyarrs:6262"}}, want: nil},
		{name: "holyarrs with a bad address", env: []map[string]string{{"HOLYARRS_HOST": "holyarrs:6262", "HOLYARRS_API_KEY": "hak_key"}}, want: nil},
		{name: "radarr without a root folder", env: []map[string]string{{"RADARR_HOST": "http://radarr:7878", "RADARR_TOKEN": "token", "RADARR_QUALITY_PROFILE_ID": "1"}}, want: nil},
		{name: "radarr with a quality profile that is not a number", env: []map[string]string{{"RADARR_HOST": "http://radarr:7878", "RADARR_TOKEN": "token", "RADARR_ROOT": "/movies", "RADARR_QUALITY_PROFILE_ID": "hd"}}, want: nil},
		// A half-set app does not take a whole one down with it.
		{name: "sonarr beside half a radarr", env: []map[string]string{sonarrEnv, {"RADARR_HOST": "http://radarr:7878"}}, want: []string{"sonarr"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			swappedEnv(t, c.env...)
			initConfig()

			var got []string
			for _, a := range apps {
				got = append(got, a.name)
			}
			if len(got) != len(c.want) {
				t.Fatalf("set up %v, want %v", got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Fatalf("set up %v, want %v", got, c.want)
				}
			}
		})
	}
}

func TestAddTitleGoesToEveryAppThatTakesTheKind(t *testing.T) {
	was := apps
	t.Cleanup(func() { apps = was })

	var got []string
	refusal := errors.New("refused")
	apps = []app{
		// A refusal here must not keep the title from the next app.
		{name: "holyarrs", movie: recorder(&got, "holyarrs movie", refusal), show: recorder(&got, "holyarrs show", refusal)},
		{name: "radarr", movie: recorder(&got, "radarr movie", nil)},
		{name: "sonarr", show: recorder(&got, "sonarr show", nil)},
	}

	addTitle(context.Background(), imdb.IMDBEntity{ID: "tt0111161", IsMovie: true})
	if want := []string{"holyarrs movie", "radarr movie"}; !same(got, want) {
		t.Errorf("a movie went to %v, want %v", got, want)
	}

	got = nil
	addTitle(context.Background(), imdb.IMDBEntity{ID: "tt10048342"})
	if want := []string{"holyarrs show", "sonarr show"}; !same(got, want) {
		t.Errorf("a show went to %v, want %v", got, want)
	}
}

// recorder is an add call that notes it ran.
func recorder(got *[]string, name string, err error) func(context.Context, string) error {
	return func(context.Context, string) error {
		*got = append(*got, name)
		return err
	}
}

func same(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// swappedEnv points the package at env for the rest of the test, with every
// name not in it left empty.
func swappedEnv(t *testing.T, env ...map[string]string) {
	t.Helper()
	values := map[string]string{}
	for _, m := range env {
		for k, v := range m {
			values[k] = v
		}
	}
	was := getenv
	getenv = func(name string) string { return values[name] }
	t.Cleanup(func() { getenv = was })
}
