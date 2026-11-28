# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Status

Step 1 of the build order has been written (2026-11-29) and is waiting for the owner to verify it with Docker and a Groq key. Steps 2 and 3 are not started. The full plan is in `/Users/rutwik/.claude/plans/distributed-dancing-chipmunk.md`.

## Decisions

- **Backend:** Go, standard library `net/http`, SQLite through a pure-Go driver (no CGO). It holds every API key. The browser never calls a provider directly, because the live link is public.
- **Frontend:** React with TypeScript.
- **Serving:** `docker compose` runs an nginx container and the Go container. nginx serves the built frontend and proxies `/api` to Go. The Cloudflare tunnel points at nginx.
- **Versions:** use the latest stable version of every library, tool and base image, pinned exactly. Check the current version when adding a dependency instead of relying on memory.
- **Voice pipeline:** speech-to-text, then the LLM returns a structured intent, then Go applies the product rules, then the reply is shown and spoken. It's a pipeline rather than one multimodal audio-to-LLM call, because the confirmation rules need a transcript that is separate from the model's decision. Keep "voice → intent" behind one interface so an audio-in model can be swapped in later.
- **LLM:** Groq free tier, called through the OpenAI-compatible API, so another provider (e.g. OpenRouter) is an environment-variable change only.
- **Speech:** Sarvam for speech-to-text and text-to-speech. Use Bulbul v4, not v3, which is reported to reach end of life in November 2026. Fallbacks: Groq Whisper for speech-to-text, the browser's built-in voice for spoken replies.
- **Quota protection:** the live link is public, so the backend caps provider calls per shop and per day. Free credits (Sarvam is about ₹100) must not run out during evaluation.
- **Owner/Helper:** a simple mode toggle with no login. A helper can ask questions and record sales and goods received. Only the owner can edit prices, inventory and nicknames. Today shows who made each change.
- **Demo shops:** on a visitor's first request the backend creates a shop seeded with demo products, and sends its random ID in an HttpOnly cookie. Every table has `shop_id` and every query filters by it. Shops unused for 7 days are deleted. Data lives only in SQLite on the server, never in browser storage. In Round 3, a login replaces the cookie and the data model stays the same.
- **Languages for Round 2:** Hindi, English and Hinglish only. Other languages can appear as "coming soon" in Settings.

## What this is

A hackathon Round 2 entry for the theme **Livelihoods and small business**. It builds on the Round 1 idea: a voice-first assistant for small kirana shopkeepers in India. The assistant knows the shop's inventory, prices, suppliers and sales. The brief requires that the main task is done by speaking. The shopkeeper asks about stock and prices, and reports sales or goods received, in Hindi, English or Hinglish, without stopping work.

First target users: Hindi-speaking shop owners and helpers who already use a smartphone for UPI and WhatsApp.

## Submission constraints (these shape the code)

- **Any stack, but it must run with `docker compose up`.** This is checked. A broken compose setup fails the submission, and a verified submission can't be changed.
- **Starts without a `.env` file or real keys.** `docker compose up` on a fresh clone must start and show the main screen with seed data. A feature that needs a missing key shows "key not set" instead of crashing. Never commit real keys.
- **`.env.example`** lists every environment variable with placeholder values. Keep it in sync whenever a variable is added.
- **Providers:** the LLM and speech services use free-tier API keys. Their cost and availability risks go in the deck.
- **YouTube demo, up to 3 minutes, public or unlisted.** The "Done when" scenarios below are the demo script, so they must work reliably end to end with voice input.
- **Pitch deck PDF**, at most 30 pages and 10 MB. Only its text is read, not the images. It must cover problem and solution, addressable market, third-party dependencies (voice providers, models, APIs) with their cost or availability risks, and the go-to-market plan.
- **Live link** is optional, a small bonus. The owner hosts it with a Cloudflare tunnel (`cloudflared`). It must be a public URL with no login, show the same prototype as the repo, and stay up during evaluation.
- **Round 3 continues this same idea**, so build it to be extended, not thrown away.
- The repo must stay public until Round 2 results are out, or until Round 3 ends if shortlisted.

## Product rules

The LLM never writes stock directly. It returns a structured intent (action, product, quantity, unit, confidence). Code then matches the product, applies the confirmation rules below, and only after that changes stock.

- **Low confidence:** if LLM confidence is below 0.7 or the speech engine is unsure, never change stock. Ask back, for example "Kya aapne '5 packet biscuit' kaha?", with Yes/No buttons.
- **Every stock change is confirmed** and can be undone.
- **Look-alike numbers** (pandrah 15 / pachaas 50) are always confirmed, with the digits shown on screen.
- **Hindi quantities:** number words and fractions ("paanch" = 5, "dedh kilo" = 1.5 kg) with units (kg, packet, etc.).
- **Product matching** uses aliases and loose spelling ("sarf" finds Surf Excel). The owner can add nicknames ("laal sabun" = Lifebuoy).
- **Mixed-language input** is accepted ("Do kilo sugar ka stock check karo"). With the reply-language setting "Same as I speak", reply in the language most of the words were in.
- **No mic:** if the mic is blocked or unsupported, say so and switch to the text box.
- **Stock drift** is the main product risk: missed sales, misheard commands, unlogged deliveries. Mitigations are confirm-every-change, never-update-when-unsure, and a quick weekly recount of fast-moving items.

## Screens and UI

- **Home:** mic, last 5 replies, low-stock badge, Owner/Helper switch.
- **Inventory:** search, edit.
- **Today:** sales, stock received.
- **Settings:** languages, nicknames.

Text at least 18px, buttons at least 56px tall, high contrast, usable with one hand.

## Build order

Test each step before starting the next.

1. Data, Inventory, and the text box → LLM → reply card.
2. Mic and spoken replies.
3. Confirmations, Undo, low stock, Today and Settings.

## Done when

- "Paanch packet Parle-G bik gaye" asks for confirmation, lowers Parle-G by 5 and says how many are left.
- "Do we have dedh kilo cheeni?" gives the current sugar stock.
- "Kya khatam hone wala hai?" lists the low-stock items.
- A command it isn't sure about never changes stock.

## Commands

Fast checks (Claude may run these):

```sh
go -C /Users/rutwik/Desktop/my-stuff/work/hackos/backend build ./...
go -C /Users/rutwik/Desktop/my-stuff/work/hackos/backend vet ./...
gofmt -l /Users/rutwik/Desktop/my-stuff/work/hackos/backend
npm --prefix /Users/rutwik/Desktop/my-stuff/work/hackos/frontend run typecheck
npm --prefix /Users/rutwik/Desktop/my-stuff/work/hackos/frontend run build   # tsc + vite, about 1 s
```

The owner runs the full stack: `docker compose up --build`, then opens http://localhost:8080.

For local development, run `go -C backend run ./cmd/server` (API on :8080) and `npm --prefix frontend run dev` (Vite on :5173, proxying `/api`).

There are no tests. Don't add any unless the owner asks.

## Architecture

**Containers.** `docker-compose.yml` runs `api` (Go, port 8080, SQLite on the `shopdata` volume at `/data/shop.db`) and `web` (nginx). nginx serves `frontend/dist`, proxies `/api/` to `api:8080`, and passes `X-Forwarded-Proto` through so cookies are `Secure` behind the Cloudflare tunnel. `.env` is optional (`required: false`).

**Command flow** (`POST /api/command`):

1. `internal/shop` middleware loads or creates the demo shop from the `shop` cookie. Every route except `/api/health` runs inside it. Get the id with `shop.FromContext`.
2. `internal/intent` sends only the system prompt (`prompt.go`) and the user's text to the LLM, with a strict JSON schema. It returns an `Intent`: action, items, spoken language, `heard_roman` and confidence.
   - The product list is never in the prompt, because Groq's free tier is about 8K tokens a minute.
   - Token usage is logged per call as "llm usage".
   - With no key it uses `NoKeyParser`, which leads to a `key_missing` reply.
3. `internal/command`:
   - matches `product_text` with `internal/match` (aliases, Roman-Hindi spelling loosening, edit distance; one match, ambiguous, or not found);
   - converts quantities to base units;
   - answers questions from the store;
   - for sales and deliveries, writes a `pending` row and returns a `confirm` reply.
4. `POST /api/pending/{id}/confirm` applies the pending change and writes `movements` rows in one transaction. The client only ever sends a pending id, never stock numbers.

**Replies.** Every user-facing sentence is a template in `internal/command/templates.go`, with three forms: English, Hindi in Roman script (`display`) and Hindi in Devanagari (`speech`). The LLM never writes reply text. A `Reply` carries `retry` and `retry_after_sec` when the provider is busy, and the frontend shows a retry button.

**Units.** Stock is stored as whole base units: grams for kg/g, ml for l/ml, a count otherwise. The API sends display units (kg, L, packets). Conversions are `model.Unit.BaseFactor` and `toDisplay`/`toBase` in `internal/api/products.go`.

**Seed data.** `internal/store/seed.go`. The demo lines depend on it: Sugar is 25 kg, Parle-G is 48 packets, and 5 items start low.

**Role.** The frontend sends `X-Role: owner|helper`, and a missing header means helper. Only the owner may `PATCH /api/products/{id}`. This is a mode switch, not security.

**Frontend.** In `frontend/src`:
- `api/` has the typed client, the TanStack Query hooks, and `types.ts`, which mirrors the Go JSON.
- `pages/` has Home (text box, last 5 reply cards, Yes/No, retry) and Inventory (search, owner edit).
- UI labels are in `strings.ts`. `1rem` is 18px (`index.css`), so `min-h-14` buttons are 63px.
- `App` waits for `/api/session` before rendering pages, so the shop cookie exists before parallel requests.
