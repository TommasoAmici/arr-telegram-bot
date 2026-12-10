package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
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

	// HolyArrs takes the places of Radarr and Sonarr when it is set.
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

var cfg Config

var holyArrs *holyarrs.Client

func initConfig() {
	slog.Info("reading configuration from environment")
	cfg = Config{
		TelegramToken:  os.Getenv("TELEGRAM_TOKEN"),
		HolyArrsHost:   os.Getenv("HOLYARRS_HOST"),
		HolyArrsAPIKey: os.Getenv("HOLYARRS_API_KEY"),
		RadarrHost:     os.Getenv("RADARR_HOST"),
		RadarrToken:    os.Getenv("RADARR_TOKEN"),
		RadarrRoot:     os.Getenv("RADARR_ROOT"),
		SonarrHost:     os.Getenv("SONARR_HOST"),
		SonarrToken:    os.Getenv("SONARR_TOKEN"),
		SonarrRoot:     os.Getenv("SONARR_ROOT"),
	}
	if cfg.HolyArrsHost != "" || cfg.HolyArrsAPIKey != "" {
		if cfg.HolyArrsHost == "" || cfg.HolyArrsAPIKey == "" {
			slog.Error("HOLYARRS_HOST and HOLYARRS_API_KEY must be set together")
			os.Exit(1)
		}
		client, err := holyarrs.New(cfg.HolyArrsHost, cfg.HolyArrsAPIKey)
		if err != nil {
			slog.Error("HOLYARRS_HOST is not usable", "host", cfg.HolyArrsHost, "err", err)
			os.Exit(1)
		}
		holyArrs = client
		return
	}
	radarrQP, err := strconv.ParseInt(os.Getenv("RADARR_QUALITY_PROFILE_ID"), 10, 64)
	if err != nil {
		slog.Error("RADARR_QUALITY_PROFILE_ID must be an integer")
		os.Exit(1)
	}
	cfg.RadarrQualityProfileID = radarrQP
	sonarrQP, err := strconv.ParseInt(os.Getenv("SONARR_QUALITY_PROFILE_ID"), 10, 64)
	if err != nil {
		slog.Error("SONARR_QUALITY_PROFILE_ID must be an integer")
		os.Exit(1)
	}
	cfg.SonarrQualityProfileID = sonarrQP
}

func addMovieToRadarr(imdbID string) error {
	slog.Info("adding movie to radarr", "imdb_id", imdbID)

	c := starr.New(cfg.RadarrToken, cfg.RadarrHost, 5*time.Second)
	r := radarr.New(c)
	mov, err := r.LookupIMDB(imdbID)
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
	_, err = r.AddMovie(&movie)
	return err
}

func addSeriesToSonarr(imdbID string) error {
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
	_, err = s.AddSeries(&toAdd)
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

// addTitle adds the title through HolyArrs when it is set up, else through
// Radarr and Sonarr.
func addTitle(ctx context.Context, entity imdb.IMDBEntity) error {
	if holyArrs != nil {
		if entity.IsMovie {
			return addMovieToHolyArrs(ctx, entity.ID)
		}
		return addSeriesToHolyArrs(ctx, entity.ID)
	}
	if entity.IsMovie {
		return addMovieToRadarr(entity.ID)
	}
	return addSeriesToSonarr(entity.ID)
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
		if err := addTitle(ctx, *entity); err != nil {
			slog.Error("failed to add title", "err", err, "imdb_id", entity.ID, "is_movie", entity.IsMovie)
		}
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
