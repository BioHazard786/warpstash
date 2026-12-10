# Warpstash

For the 2 MB screenshot you were about to upload to Big Cloud and then "share with specific people". Drop a file, get a link, and the file deletes itself when the timer runs out. No account, no tracking, no newsletter popup.

Part of the Warp family: [warplabs.info](https://warplabs.info).

## Get it

| Where        | How                                                                                   |
| ------------ | ------------------------------------------------------------------------------------- |
| **Web**      | [stash.warplabs.info](https://stash.warplabs.info). Drag, drop, send the link.        |
| **Terminal** | Nothing to install. You already have `curl`.                                          |
| **Telegram** | [@warpstash_bot](https://t.me/warpstash_bot). Forward it a file, get a link.          |
| **ShareX**   | Point your Catbox / Litterbox uploader or script at it. Same API, nothing to rewrite. |

The public instance caps files at **50 MB** with **5 GB** of disk, lmao. Please don't stash your 4K bluray rips or the server will cry.

## Use it

**In a browser:** drop a file (or a folder, which arrives as a zip), or paste text, pick how long it lives, optionally add a password or a download limit, send the link. Several files get a link each, unless you zip them into one.

**In a terminal:**

```bash
curl -F "file=@screenshot.png" https://stash.warplabs.info/                          # lives 24h, prints the link
curl -F "file=@secrets.env" -F "burn=true" https://stash.warplabs.info/             # gone after one download
curl -F "file=@invite.pdf" -F "downloads=3" https://stash.warplabs.info/            # gone after three (or use the X-Downloads header)
curl -F "file=@dump.sql" -F "time=1d12h" https://stash.warplabs.info/               # any mix of m, h, d, w
curl -F "file=@payroll.xlsx" -F "password=correct-horse" https://stash.warplabs.info/
dmesg | curl -T - "https://stash.warplabs.info/upload?filename=dmesg.log&time=12h"  # pipe output to a link

curl -OJ https://stash.warplabs.info/f/a8X2mP9z.png                                 # download, original name
curl -OJ -H "X-Password: correct-horse" https://stash.warplabs.info/f/a8X2mP9z.xlsx # a protected one

# delete early: ask for JSON to get the delete_url, then DELETE it
curl -H "Accept: application/json" -F "file=@notes.txt" https://stash.warplabs.info/
curl -X DELETE "<delete_url from the JSON>"
```

**`wget`**, for the contrarians:

```bash
wget --post-file=report.pdf --header="X-Filename: report.pdf" --header="X-Expiry: 24h" https://stash.warplabs.info/ -qO -
wget --post-file=secrets.env "https://stash.warplabs.info/upload?filename=secrets.env&burn=true" -qO -
wget --content-disposition https://stash.warplabs.info/f/a8X2mP9z.png
```

**One word instead of a curl incantation:** drop these into `~/.bashrc` or `~/.zshrc`.

```bash
# warp <file> [time] [password]
warp() {
    curl -F "file=@$1" ${2:+--form-string "time=$2"} ${3:+--form-string "password=$3"} https://stash.warplabs.info/
}

# warp-burn <file> [password]
warp-burn() {
    curl -F "file=@$1" -F "burn=true" ${2:+--form-string "password=$2"} https://stash.warplabs.info/
}

# warp-get <url> [password]
warp-get() {
    curl -OJ ${2:+-H "X-Password: $2"} "$1"
}
```

Passwords typed on the command line land in your shell history. Start the line with a space (with `HISTCONTROL=ignorespace`) to keep it out.

## Why use it

- **It cleans up after itself.** Pick a preset or type any lifetime (`90m`, `5d`, `2w`, up to 30 days by default). Time's up, file's gone.
- **Burn after reading.** One download and it vanishes. Or allow a few and it vanishes after the last.
- **Link previews can't burn it.** Discord and Slack love to open links. We slap their hands away; only a real download counts.
- **Optional password.** The name and size stay hidden until it's unlocked, and wrong guesses never burn the file.
- **Tiny.** One binary with SQLite inside.

## Things it won't do

- Encrypt your files. The server stores them as they are, so whoever runs it can read them. For secrets, use [Warpvault](https://github.com/BioHazard786/warpvault).
- Keep your stuff forever. It's a stash, not a drive.
- Send device to device. That's [WarpDrop](https://github.com/BioHazard786/warpdrop).

## Self-host

```bash
curl -fsSL https://raw.githubusercontent.com/BioHazard786/warpstash/main/docker-compose.yml -o docker-compose.yml
curl -fsSL https://raw.githubusercontent.com/BioHazard786/warpstash/main/.env.example -o .env
docker compose up -d     # set WARPSTASH_BASE_URL in .env first
```

One small container, put any reverse proxy in front. Limits, the Telegram bot and everything else are in [DEPLOY.md](DEPLOY.md).

## Hack on it

`backend/` Go server and Telegram bot · `web/` React app.

`make dev-web` for the UI with hot reload, `make run` for the whole thing, `make test` for every test. CI runs the rest; see [.github/workflows/ci.yml](.github/workflows/ci.yml).

## License

[MIT](LICENSE). Self-host it, share files, let them burn.
