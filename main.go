package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/tommasoamici/arr-telegram-bot/pkg/holyarrs"
	imdb "github.com/tommasoamici/arr-telegram-bot/pkg/imdb"
	"github.com/tommasoamici/arr-telegram-bot/pkg/letterboxd"
	tvdb "github.com/tommasoamici/arr-telegram-bot/pkg/tdvb"
	"github.com/tommasoamici/arr-telegram-bot/pkg/wikidata"
	"github.com/tommasoamici/arr-telegram-bot/pkg/wikipedia"
	"golift.io/starr"
	"golift.io/starr/radarr"
	"golift.io/starr/sonarr"
)

type Config struct {
	TelegramToken string

	HolyArrsHost   string
	HolyArrsAPIKey string

	RadarrHost             string
	RadarrToken            string
	RadarrRoot             string
	RadarrQualityProfileID int64
	SonarrHost             string
	SonarrToken            string
	SonarrRoot             string
	SonarrQualityProfileID int64
}

// app is one place titles are added to: its name for the log, and the call
// that adds a movie and the one that adds a show. A nil call means the app
// takes no titles of that kind.
type app struct {
	name  string
	movie func(ctx context.Context, imdbID string) error
	show  func(ctx context.Context, imdbID string) error
}

// setting is one variable an app is set up with.
type setting struct {
	name  string
	value string
}

// getenv reads the environment; tests put their own in.
var getenv = os.Getenv

var cfg Config

// apps are the apps set up in the environment. Every app is optional: a
// title goes to each one that is set up and takes its kind.
var apps []app

var holyArrs *holyarrs.Client

func initConfig() {
	slog.Info("reading configuration from environment")
	cfg = Config{
		TelegramToken:  getenv("TELEGRAM_TOKEN"),
		HolyArrsHost:   getenv("HOLYARRS_HOST"),
		HolyArrsAPIKey: getenv("HOLYARRS_API_KEY"),
		RadarrHost:     getenv("RADARR_HOST"),
		RadarrToken:    getenv("RADARR_TOKEN"),
		RadarrRoot:     getenv("RADARR_ROOT"),
		SonarrHost:     getenv("SONARR_HOST"),
		SonarrToken:    getenv("SONARR_TOKEN"),
		SonarrRoot:     getenv("SONARR_ROOT"),
	}
	apps, holyArrs = nil, nil
	if a, ok := holyArrsFromEnv(); ok {
		apps = append(apps, a)
	}
	if a, ok := radarrFromEnv(); ok {
		apps = append(apps, a)
	}
	if a, ok := sonarrFromEnv(); ok {
		apps = append(apps, a)
	}
	if len(apps) == 0 {
		slog.Warn("no app is set up: nothing will be added")
	}
}

// holyArrsFromEnv sets up HolyArrs when its address and key are set.
func holyArrsFromEnv() (app, bool) {
	if !setUp("HolyArrs", setting{"HOLYARRS_HOST", cfg.HolyArrsHost}, setting{"HOLYARRS_API_KEY", cfg.HolyArrsAPIKey}) {
		return app{}, false
	}
	client, err := holyarrs.New(cfg.HolyArrsHost, cfg.HolyArrsAPIKey)
	if err != nil {
		slog.Warn("leaving HolyArrs out", "err", err)
		return app{}, false
	}
	holyArrs = client
	return app{name: "holyarrs", movie: addMovieToHolyArrs, show: addSeriesToHolyArrs}, true
}

// radarrFromEnv sets up Radarr when everything its add asks for is set.
func radarrFromEnv() (app, bool) {
	profile := getenv("RADARR_QUALITY_PROFILE_ID")
	if !setUp("Radarr",
		setting{"RADARR_HOST", cfg.RadarrHost},
		setting{"RADARR_TOKEN", cfg.RadarrToken},
		setting{"RADARR_ROOT", cfg.RadarrRoot},
		setting{"RADARR_QUALITY_PROFILE_ID", profile},
	) {
		return app{}, false
	}
	id, err := strconv.ParseInt(profile, 10, 64)
	if err != nil {
		slog.Warn("leaving Radarr out: RADARR_QUALITY_PROFILE_ID must be an integer")
		return app{}, false
	}
	cfg.RadarrQualityProfileID = id
	return app{name: "radarr", movie: addMovieToRadarr}, true
}

// sonarrFromEnv sets up Sonarr when everything its add asks for is set.
func sonarrFromEnv() (app, bool) {
	profile := getenv("SONARR_QUALITY_PROFILE_ID")
	if !setUp("Sonarr",
		setting{"SONARR_HOST", cfg.SonarrHost},
		setting{"SONARR_TOKEN", cfg.SonarrToken},
		setting{"SONARR_ROOT", cfg.SonarrRoot},
		setting{"SONARR_QUALITY_PROFILE_ID", profile},
	) {
		return app{}, false
	}
	id, err := strconv.ParseInt(profile, 10, 64)
	if err != nil {
		slog.Warn("leaving Sonarr out: SONARR_QUALITY_PROFILE_ID must be an integer")
		return app{}, false
	}
	cfg.SonarrQualityProfileID = id
	return app{name: "sonarr", show: addSeriesToSonarr}, true
}

// setUp says whether every setting of an app is filled in. An app with none
// of them is not set up at all, which is fine; one with only some is a
// mistake, and the log says which are missing.
func setUp(name string, settings ...setting) bool {
	var unset []string
	for _, s := range settings {
		if strings.TrimSpace(s.value) == "" {
			unset = append(unset, s.name)
		}
	}
	switch {
	case len(unset) == len(settings):
		return false
	case len(unset) > 0:
		slog.Warn("leaving "+name+" out, these are not set", "unset", strings.Join(unset, ", "))
		return false
	}
	return true
}

func addMovieToRadarr(ctx context.Context, imdbID string) error {
	slog.Info("adding movie to radarr", "imdb_id", imdbID)

	c := starr.New(cfg.RadarrToken, cfg.RadarrHost, 5*time.Second)
	r := radarr.New(c)
	mov, err := r.LookupIMDBContext(ctx, imdbID)
	if err != nil {
		slog.Error("failed to lookup movie in IMDB")
		return err
	}
	addOptions := radarr.AddMovieOptions{
		SearchForMovie: true,
		Monitor:        "movieOnly",
	}
	movie := radarr.AddMovieInput{
		Monitored:           true,
		MinimumAvailability: radarr.AvailabilityReleased,
		AddOptions:          &addOptions,
		QualityProfileID:    cfg.RadarrQualityProfileID,
		RootFolderPath:      cfg.RadarrRoot,
		TmdbID:              mov.TmdbID,
	}
	_, err = r.AddMovieContext(ctx, &movie)
	return err
}

func addSeriesToSonarr(ctx context.Context, imdbID string) error {
	slog.Info("adding series to sonarr", "imdb_id", imdbID)

	tvdb, err := tvdb.LookupFromIMDBId(imdbID)
	if err != nil {
		return err
	}

	c := starr.New(cfg.SonarrToken, cfg.SonarrHost, 5*time.Second)
	s := sonarr.New(c)

	addOptions := sonarr.AddSeriesOptions{
		SearchForMissingEpisodes: true,
		Monitor:                  sonarr.MonitorPilot,
	}
	toAdd := sonarr.AddSeriesInput{
		Title:            "tbd",
		Monitored:        true,
		SeasonFolder:     true,
		TvdbID:           tvdb.Series.SeriesID,
		QualityProfileID: cfg.SonarrQualityProfileID,
		RootFolderPath:   cfg.SonarrRoot,
		AddOptions:       &addOptions,
	}
	_, err = s.AddSeriesContext(ctx, &toAdd)
	return err
}

func addMovieToHolyArrs(ctx context.Context, imdbID string) error {
	slog.Info("asking holyarrs for movie", "imdb_id", imdbID)

	tmdbID, err := wikidata.TMDBMovieID(ctx, imdbID)
	if err != nil {
		return err
	}
	return holyArrs.AskMovie(ctx, tmdbID)
}

func addSeriesToHolyArrs(ctx context.Context, imdbID string) error {
	slog.Info("asking holyarrs for show", "imdb_id", imdbID)

	return holyArrs.AskShow(ctx, imdbID)
}

// addTitle adds the title to every app set up for its kind. One app
// refusing a title does not keep it from the others.
func addTitle(ctx context.Context, entity imdb.IMDBEntity) {
	for _, a := range apps {
		add := a.movie
		if !entity.IsMovie {
			add = a.show
		}
		if add == nil {
			continue
		}
		if err := add(ctx, entity.ID); err != nil {
			slog.Error("failed to add title", "app", a.name, "imdb_id", entity.ID, "err", err)
		}
	}
}

// errNoSource says the link is from none of the sites the bot reads.
var errNoSource = errors.New("link is from no site the bot reads: imdb, letterboxd or wikipedia")

// lookupTitle finds the title behind a link from IMDb, Letterboxd or
// Wikipedia.
func lookupTitle(ctx context.Context, rawURL string) (*imdb.IMDBEntity, error) {
	id, err := imdbID(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	return imdb.LookupID(id)
}

// imdbID finds the IMDb id behind a link, whichever of those sites it is
// from.
func imdbID(ctx context.Context, rawURL string) (string, error) {
	if id, err := imdb.IDFromURL(rawURL); err == nil {
		return id, nil
	} else if !errors.Is(err, imdb.ErrNotIMDBUrl) {
		return "", err
	}
	if id, err := letterboxd.IMDbID(rawURL); err == nil {
		return id, nil
	} else if !errors.Is(err, letterboxd.ErrNotLetterboxdUrl) {
		return "", err
	}
	item, err := wikipedia.WikidataID(rawURL)
	if errors.Is(err, wikipedia.ErrNotWikipediaUrl) {
		return "", errNoSource
	}
	if err != nil {
		return "", err
	}
	return wikidata.IMDbID(ctx, item)
}

func handler(ctx context.Context, b *bot.Bot, update *models.Update) {
	for _, e := range update.Message.Entities {
		var url string
		if e.Type == models.MessageEntityTypeTextLink {
			url = e.URL
		}
		if e.Type == models.MessageEntityTypeURL {
			url = update.Message.Text[e.Offset : e.Offset+e.Length]
		}
		if url == "" {
			continue
		}
		slog.Info("url found", "url", url)

		entity, err := lookupTitle(ctx, url)
		if err != nil {
			slog.Error("failed to find a title behind the url", "err", err)
			continue
		}
		addTitle(ctx, *entity)
	}
}

func main() {
	initConfig()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	opts := []bot.Option{
		bot.WithDefaultHandler(handler),
	}

	b, err := bot.New(cfg.TelegramToken, opts...)
	if err != nil {
		panic(err)
	}

	slog.Info("starting bot")
	b.Start(ctx)
}
