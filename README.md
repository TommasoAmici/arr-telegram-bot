# arr-telegram-bot

A Telegram bot that listens to incoming messages and finds movies and shows
from IMDB, Letterboxd and Wikipedia links to add in Radarr, Sonarr or
HolyArrs. A Letterboxd or Wikipedia link works the same way, `boxd.it` short
links and other languages included.

The bot itself is silent, so I suggest you use the same token in Radarr and
Sonarr as well so that you get notifications when shows and movies are
added.

## Running the bot

I build a Docker image you can use.

```sh
docker run --rm tommasoamici/arr-telegram-bot:latest
```

### Configure environment

You'll need to provide this variable to the container.

- `TELEGRAM_TOKEN`: ask BotFather for one

Then set up any of HolyArrs, Radarr and Sonarr. Each is optional, and a title
goes to every one of them you set up: with only Sonarr, shows are added and
movies are left alone. An app whose settings are only half filled in is left
out too, and the log names the variables it is missing.

#### HolyArrs

- `HOLYARRS_HOST`: the address of your HolyArrs, such as `http://server:6262`,
  with the URL base in front if you set one
- `HOLYARRS_API_KEY`: a key made in Settings > API > API keys, with the `write`
  scope and made by someone who may ask for titles

A movie is asked by its TMDB id, which the bot looks up on Wikidata from the
IMDb id; a show is asked by its IMDb id. Asks come from the person who made the
key, so HolyArrs' weekly limits and request rules apply: approve them on the
Requests page, or set your rules so they are approved for you.

#### Radarr and Sonarr

Every variable of an app you set up is needed.

- `RADARR_HOST`
- `RADARR_TOKEN`
- `RADARR_ROOT`: the directory where you store your media
- `RADARR_QUALITY_PROFILE_ID`: the number of the quality profile to use
- `SONARR_HOST`
- `SONARR_TOKEN`
- `SONARR_ROOT`: the directory where you store your media
- `SONARR_QUALITY_PROFILE_ID`: the number of the quality profile to use

## Why not use Addarr?

[Addarr](https://github.com/Waterboy1602/Addarr) takes a
different approach by providing menus and commands to search,
`arr-telegram-bot` is a hands off helper that adds anything
it comes across.

This is very practical if you have a shared group chat so
anyone can send links without having to fiddle with a bot.
