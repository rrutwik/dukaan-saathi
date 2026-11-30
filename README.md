# Dukaan Saathi

[![CI](https://github.com/rrutwik/dukaan-saathi/actions/workflows/ci.yml/badge.svg)](https://github.com/rrutwik/dukaan-saathi/actions/workflows/ci.yml)
[![CodeQL](https://github.com/rrutwik/dukaan-saathi/actions/workflows/codeql.yml/badge.svg)](https://github.com/rrutwik/dukaan-saathi/actions/workflows/codeql.yml)

A voice-first assistant for small kirana shops in India. The shopkeeper holds the mic and says what happened, in Hindi, English or Hinglish, without stopping work: what sold, what arrived, what is running low, what will expire, what to order.

## Run it

```sh
docker compose up --build
```

Open http://localhost:8080. No `.env` and no keys are needed to start: the demo shop, Inventory and Today work, and commands reply "key not set".

To turn on commands and voice, copy `.env.example` to `.env`, add the keys, and run `docker compose up --build` again:

- a free [Groq API key](https://console.groq.com/keys) for understanding commands (and the Whisper speech fallback);
- a [Sarvam API key](https://dashboard.sarvam.ai) for Indian-language speech-to-text and spoken replies. Without it, Groq Whisper hears the mic and the browser's own voice speaks.

## Try these

Hold the yellow mic and say, or type:

| Say | What happens |
|---|---|
| Paanch packet Parle-G bik gaye | Asks for confirmation. Yes lowers Parle-G from 48 to 43 and says how many are left. Undo works for 10 minutes. |
| Do we have dedh kilo cheeni? | Answers with the sugar stock (25 kg). |
| Kya khatam hone wala hai? | Lists the low-stock items and how many days each lasts. |
| Kya expire hone wala hai? | Expired and soon-expiring batches, each with what to do: remove, discount, return to the supplier, or sell first. |
| Kya order karna hai? | What to order, how much and from whom, from the last two weeks of sales. |
| parso 140 maggi aayi 12 rupee kharid MRP 15, aaj 100 bik gayi | One card for a delivery dated two days ago and a sale. The old ₹14 stock is sold first. |
| Pandrah packet Maggi bik gaye | Shows **15** large, "not 50", before anything is saved. |
| Aaj kitna kamaya? | Today's sales, money in and profit (the profit is shown to the Owner only). |

Each browser gets its own demo shop with about 40 products and four weeks of sales history, so testers never see each other's changes. Shops unused for 7 days are deleted.

## What keeps the stock right

- **The LLM never writes stock and never states a number.** It only turns the sentence into JSON (actions, product words, quantities, prices, dates, confidence). Go code matches products, applies the rules, and writes every reply from templates.
- **Every change needs a Yes**, and the card shows each product's stock before and after.
- **Unsure means ask.** Below 0.7 confidence the card asks "Kya aapne '…' kaha?". An unknown product or a missing quantity changes nothing.
- **Look-alike numbers** (pandrah 15 / pachaas 50, 13–19 and 30–90) are always shown large.
- **Undo** within 10 minutes, from the card or the Today tab.
- **Batches:** stock is held per MRP, cost and expiry. Sales take the first-expiring batch first and never expired stock, and a packet can't be sold above its printed MRP.
- **Weekly count:** the 8 fastest sellers are listed for a quick shelf count, which corrects missed sales.
- **Owner and Helper:** a helper records sales and removes expired or damaged stock. Deliveries, prices, edits, nicknames and profit are for the Owner.

## How it works

```
mic → speech-to-text (Sarvam, or Groq Whisper) ─┐
text box ───────────────────────────────────────┴→ LLM: structured intent only (Groq)
  → Go: match products, check the rules
      → question: answer from the database and sales history
      → sale / delivery / removal: one confirm card → Yes → saved and logged → Undo
  → reply on screen, and spoken (Sarvam Bulbul, or the browser's voice)
```

The previous exchange is sent along with each command, so follow-ups like "5" (after "How much?") or "nahi, 15" are understood. Identical commands are parsed once per day and shared across shops, to stay inside the free tier.

## Live link

The live link is a Cloudflare tunnel to nginx. Voice needs it on phones, because browsers only allow the mic on https.

```sh
docker compose up --build -d
# Quick tunnel: prints an https://….trycloudflare.com link. The link changes each time it starts.
cloudflared tunnel --url http://localhost:8080
```

For a link that stays the same through evaluation, use a named tunnel on your own domain:

```sh
cloudflared tunnel login
cloudflared tunnel create dukaan
cloudflared tunnel route dns dukaan dukaan.example.com
cloudflared tunnel run --url http://localhost:8080 dukaan
```

Keep the machine awake while it serves (`caffeinate -dims` on macOS).

## Logs

The API writes one JSON line per event to `logs/app.log` in the repo folder (and to stdout), so you can see who used the demo and what they did. The file survives rebuilds. The app runs as a non-root user, so create the folder writable once before `docker compose up`:

```sh
mkdir -p logs && chmod 777 logs
```

Without it the app still starts, logs to stdout only, and says so. At start, a log over 50 MB is moved to `logs/app.log.1`.

The events:

| `msg` | When | Fields |
|---|---|---|
| `new shop` | A browser opens the app for the first time | `shop`, `ip`, `user_agent`, `referer` |
| `visitor location` | Right after `new shop` (public IPs only) | `shop`, `ip`, `city`, `region`, `country`, `loc`, `org`, `timezone` |
| `request` | Every API call (not `/api/health`) | `method`, `path`, `status`, `ms`, `shop`, `role`, `ip`, `forwarded_for`, `user_agent` |
| `command` | Every typed or spoken command | `shop`, `role`, `source`, `text`, `heard`, `confidence`, `steps`, `reply_kind`, `reply`, `pending` |
| `decision` | Yes, No or Undo | `choice`, `pending`, `shop`, `role`, `result`, `reply` |

```sh
tail -f logs/app.log                          # follow everything
grep '"msg":"new shop"' logs/app.log          # who opened it
grep '"msg":"visitor location"' logs/app.log  # where they were
grep '"msg":"command"' logs/app.log           # what was said
```

The location comes from sending the visitor's IP to ipinfo.io once, in the background (`GEOIP_URL=off` turns it off). `ip` is the first `X-Forwarded-For` entry, which a client can set itself; `forwarded_for` keeps the whole chain. Docker's own copy (`docker compose logs api`) is capped at 5 files of 10 MB and is lost when the container is rebuilt. The logs hold visitors' IP addresses and what they said, so keep them private.

## Environment variables

Every variable is optional. See [`.env.example`](.env.example).

| Variable | Default | Purpose |
|---|---|---|
| `LLM_API_KEY` | empty | Key for the LLM provider. `GROQ_API_KEY` also works. |
| `LLM_BASE_URL` | `https://api.groq.com/openai/v1` | Any OpenAI-compatible API, e.g. OpenRouter. |
| `LLM_MODEL` | `openai/gpt-oss-20b` | A model with strict JSON-schema output. |
| `SARVAM_API_KEY` | empty | Sarvam speech-to-text (Saaras v4) and spoken replies (Bulbul v4). |
| `SARVAM_BASE_URL` | `https://api.sarvam.ai` | |
| `WHISPER_API_KEY` | the Groq key | Speech-to-text fallback when Sarvam has no key or is busy. |
| `WHISPER_BASE_URL` | `https://api.groq.com/openai/v1` | |
| `WHISPER_MODEL` | `whisper-large-v3-turbo` | |
| `DAILY_LLM_CALLS` | `500` | Daily caps across all shops, so free credits last. Each shop also has its own smaller cap. |
| `DAILY_STT_CALLS` | `400` | |
| `DAILY_TTS_CALLS` | `150` | After this, replies use the browser's voice. |
| `WEB_ADDR` | `8080` | Host port Compose publishes the app on, e.g. `127.0.0.1:8090` behind a host nginx. |
| `ADDR` | `:8080` | API listen address (set by Compose). |
| `DB_PATH` | `shop.db` | SQLite file (set by Compose to `/data/shop.db`). |
| `GEOIP_URL` | `https://ipinfo.io/%s/json` | Visitor location lookup for the log (`%s` is the IP); `off` turns it off. |
| `GEOIP_TOKEN` | empty | Optional ipinfo.io token for a higher limit. |
| `LOG_FILE` | `logs/app.log` | The app's own log, besides stdout (set by Compose to the repo's `logs/app.log`). |

## Develop without Docker

```sh
# API on :8080
go -C backend run ./cmd/server

# Frontend on :5173, proxying /api to :8080 (or to API_URL)
npm --prefix frontend install
npm --prefix frontend run dev
```

Stack: Go 1.27 (`net/http`, SQLite via `modernc.org/sqlite`), React 19, TypeScript 7, Vite 8, Tailwind 4, TanStack Query, nginx.
