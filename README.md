# Dukaan Saathi

A voice-first assistant for small kirana shops in India. The shopkeeper asks about stock and prices, and records sales and deliveries, in Hindi, English or Hinglish, without stopping work.

> Status: step 1 of 3. Typed commands, inventory and confirmations work. Voice input and spoken replies come in step 2.

## Run it

```sh
docker compose up --build
```

Open http://localhost:8080. No `.env` and no keys are needed to start. Without an LLM key, the app shows the demo shop's inventory, and commands reply "key not set".

To enable commands, copy `.env.example` to `.env`, add a free [Groq API key](https://console.groq.com/keys), and run `docker compose up --build` again.

## Try these

| Say or type | What happens |
|---|---|
| Paanch packet Parle-G bik gaye | Asks for confirmation. Yes lowers Parle-G from 48 to 43 and says how many are left. |
| Do we have dedh kilo cheeni? | Shows the current sugar stock (25 kg). |
| Kya khatam hone wala hai? | Lists the low-stock items. |
| Anything unclear | Asks again. Stock never changes. |

Each browser gets its own demo shop with about 40 products, so testers never see each other's changes. Shops unused for 7 days are deleted.

## How it works

```
text (voice in step 2) → LLM returns a structured intent only → Go matches products
  → question: answer from the database
  → sale / delivery: proposed change → Yes → stock updated and logged
```

- **The LLM never writes stock and never states a stock number.** It only turns the sentence into JSON: action, product words, quantity, unit, language and confidence. Go code writes every reply from templates.
- **Stock changes always need a Yes.** A command below 0.7 confidence, an unknown product, or a missing quantity changes nothing and asks again.
- **Loose matching:** "sarf" finds Surf Excel and "cheeni" finds Sugar, through aliases and spelling-tolerant matching.
- **Replies** are in Hindi (Roman script on screen) or English, following the language most of the words were in.

## Environment variables

See [`.env.example`](.env.example).

| Variable | Default | Purpose |
|---|---|---|
| `LLM_API_KEY` | empty | Key for the LLM provider. `GROQ_API_KEY` also works. |
| `LLM_BASE_URL` | `https://api.groq.com/openai/v1` | Any OpenAI-compatible API, e.g. OpenRouter. |
| `LLM_MODEL` | `openai/gpt-oss-20b` | Model with strict JSON-schema output. |
| `ADDR` | `:8080` | API listen address (set by Compose). |
| `DB_PATH` | `shop.db` | SQLite file (set by Compose to `/data/shop.db`). |

## Develop without Docker

```sh
# API on :8080
go -C backend run ./cmd/server

# Frontend on :5173, proxying /api to :8080
npm --prefix frontend install
npm --prefix frontend run dev
```

Stack: Go 1.27 (`net/http`, SQLite via `modernc.org/sqlite`), React 19, TypeScript 7, Vite 8, Tailwind 4, nginx.
