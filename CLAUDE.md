# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Status

Steps 1 and 1b (batches, expiry, multi-step commands, explained suggestions, Today tab, Owner/Helper roles) are built and were tested by the owner. Step 2 (mic and spoken replies with Sarvam) is built and was tested by the owner on 2026-11-29. Step 3 was written on 2026-11-29 and is waiting for the owner to test it. It covers:
- the "Did you say …?" card and look-alike numbers;
- Undo, Settings and the weekly count;
- follow-ups that use the previous exchange;
- the "ack" action, and the guard against a cost above the MRP;
- a responsive redesign of the frontend for phone, tablet and laptop.

Step 4 was written on 2026-11-29: the intent cache, the README update, and the nginx header fix. The owner still has to run the fresh-clone check and the live link (see the README). The full plan is in `/Users/rutwik/.claude/plans/distributed-dancing-chipmunk.md`.

A UI redesign (voice-first Home, answer-first replies, Inventory rows with filters and a product sheet, shadows instead of borders) was written on 2026-11-30 from an approved mockup and is waiting for the owner to test it. Its plan is `/Users/rutwik/.claude/plans/jiggly-seeking-fairy.md`.

## Decisions

- **Backend:** Go, standard library `net/http`, SQLite through a pure-Go driver (no CGO). It holds every API key. The browser never calls a provider directly, because the live link is public.
- **Frontend:** React with TypeScript.
- **Serving:** `docker compose` runs an nginx container and the Go container. nginx serves the built frontend and proxies `/api` to Go. The Cloudflare tunnel points at nginx.
- **Versions:** use the latest stable version of every library, tool and base image, pinned exactly. Check the current version when adding a dependency instead of relying on memory.
- **Voice pipeline:** speech-to-text, then the LLM returns a structured intent, then Go applies the product rules, then the reply is shown and spoken. It's a pipeline rather than one multimodal audio-to-LLM call, because the confirmation rules need a transcript that is separate from the model's decision. Keep "voice → intent" behind one interface so an audio-in model can be swapped in later.
- **LLM:** Groq free tier, called through the OpenAI-compatible API, so another provider (e.g. OpenRouter) is an environment-variable change only.
- **Speech:** Sarvam for speech-to-text and text-to-speech. Use Bulbul v4, not v3, which is reported to reach end of life in November 2026. Fallbacks: Groq Whisper for speech-to-text, the browser's built-in voice for spoken replies.
- **Quota protection:** the live link is public, so the backend caps provider calls per shop and per day. Free credits (Sarvam is about ₹100) must not run out during evaluation.
- **Owner/Helper:** a simple mode toggle with no login. A helper is the owner's worker and makes no business decisions: they can ask questions, record sales at the MRP (or the current rate for loose goods), and remove expired or damaged stock. Only the owner records deliveries (they carry cost, MRP and supplier), sells at a different price, and edits inventory, prices and nicknames. A helper also doesn't see the business side (`model.Role.SeesBusiness`): no profit, losses or delivery costs on Today, and only "remove expired" and "sell first" in the bell list and in spoken answers. "What to order" gives a helper the low-stock list instead. The rules are `model.Role.MayRecord`, `MaySetPrice` and `SeesBusiness`, with no permission module. One chat is shared by both roles: each message is tagged Owner or Helper, and the header turns blue in Helper mode. Today shows who made each change.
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

- **Home:**
  - a "today" strip on top: money in (opens Today), and the low and expiring counts (each asks its question);
  - a chat of the last 5 exchanges, kept in memory across tabs;
  - voice first: on phones and tablets a big turmeric mic in the centre, with a keyboard button that opens the text box. From `lg` the text box and a smaller mic sit side by side. While held, a listening panel shows a live level meter and the timer; sliding the finger away cancels;
  - the Owner/Helper switch;
  - a bell whose badge counts expiring and to-order items (red when urgent; "not selling" is listed but not counted), opening the full list with reasons. Tapping an item opens it in Inventory. On wide screens (`xl`) the list is always shown beside the chat.
  - A reply leads with its answer (a product and a big number). A confirm card shows its Yes/No result, then Undo, in the same card. Each fact appears once.
- **Inventory:** search and filter chips (All / Low / Expiring / Not selling), one row per product with at most one status pill, a sheet per product with batches and owner edits, and a weekly-count bar leading to `/inventory/count`.
- **Today:** money in, profit or loss, and the day's changes, with Undo for 10 minutes. Undone rows are greyed and struck through.
- **Settings:** reply language, nicknames (owner only), and voice status.

Text at least 18px (only tab labels, badges and timestamps may be 15–16px, `text-sm`), buttons at least 56px tall, high contrast, usable with one hand.

**Visual system** (`index.css`):
- Each colour has one job: green `brand` is Owner, indigo `helper` is Helper, turmeric `mic` is only the mic, red is only problems, and amber `confirm`/`warn` is "check this". Sold and received stock are neutral; only thrown-away stock is red.
- Mukta is the text font (Latin and Devanagari). Baloo 2 (`font-display`, and `.num` for numbers that are compared) is for headings and big numbers. Both load from Google Fonts, with system fonts as a fallback.
- Three emphasis levels: regular sentences, semibold names and labels, bold numbers. Secondary text is `muted`.
- Surfaces are set apart by a soft shadow (`surface`), not borders; buttons are filled (`btn-primary`, `btn-tonal`), never grey outlines; inputs use `field`; status tags use `pill`. These are `@utility` classes in `index.css`.
- A reply's kind shows as a small labelled header ("Check and confirm", "Did you say this?"), not a coloured edge.
- Labels are never in all caps.
- Layout:
  - **Phone and tablet:** a mode-coloured header and bottom tabs.
  - **From `lg`:** a mode-coloured sidebar instead.
  - Content is centred with a max width per page.
  - **The page scrolls, never an inner box** (nested scroll boxes were stiff on iOS). The header is `sticky`, the tabs are `fixed`, and `--header-h` and `--tabs-h` in `index.css` keep room for them. The Home composer is `sticky` above the tabs. While the command box has focus the tabs hide, so the box sits on the keyboard.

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

**GitHub:** the public repo is `rrutwik/dukaan-saathi` (renamed from `dukan-helper` on 2026-11-30; the old URL redirects), with default branch `main`. Workflows in `.github/`:
- `ci.yml` checks both apps:
  - **Go:** gofmt, vet, build, govulncheck;
  - **frontend:** `npm ci`, build, `npm audit --audit-level=high`;
  - **stack:** `docker compose up` with no `.env`, then checks the page title, `/api/health`, a seeded product and a `key_missing` reply. This is the submission's "starts without keys" rule, run on every push.
- `codeql.yml` runs CodeQL `security-extended` for Go and TypeScript, weekly too.
- `security.yml` runs gitleaks over the full history, plus dependency review on pull requests.
- `dependabot.yml` sends weekly updates for gomod, npm, the Docker base images and the actions.

Actions are pinned to exact version tags (for example `actions/checkout@v7.0.1`), not SHAs: the owner's choice. Check the latest release with `gh api repos/<owner>/<action>/releases/latest` before bumping.

## Architecture

**Logs.** `internal/reqlog` logs one `request` line per API call inside the shop middleware (shop, role, IP from `X-Forwarded-For`, user agent, status, time; `/api/health` is skipped). `shop.Middleware` logs `new shop` with the IP, and `internal/geo` then logs `visitor location` (one background ipinfo.io lookup per new shop, public IPs only, `GEOIP_URL=off` to disable), `command.Service.logCommand` logs every command (text, heard, steps, confidence, reply), and `api.logDecision` logs Yes, No and Undo. The log goes to stdout and to `LOG_FILE` (`cmd/server/logfile.go`): Compose mounts the repo's `logs/` at `/logs`, so the file survives rebuilds; the folder must be writable by the container's non-root user (`chmod 777 logs`), else the app logs to stdout only and warns. Compose caps Docker's own copy at 5 × 10 MB. The README's "Logs" section has the field list.

**Containers.** `docker-compose.yml` runs `api` (Go, port 8080, SQLite on the `shopdata` volume at `/data/shop.db`) and `web` (nginx). nginx serves `frontend/dist`, proxies `/api/` to `api:8080`, and passes `X-Forwarded-Proto` through so cookies are `Secure` behind the Cloudflare tunnel. `.env` is optional (`required: false`).

**Command flow** (`POST /api/command`):

1. `internal/shop` middleware loads or creates the demo shop from the `shop` cookie. Every route except `/api/health` runs inside it. Get the id with `shop.FromContext`.
2. `internal/intent` sends only the system prompt (`prompt.go`) and the user's text, prefixed with "Today is YYYY-MM-DD", to the LLM, with a strict JSON schema. It returns an `Intent`: up to 10 steps in spoken order (action, product, quantity or "all", unit, cost/MRP/sale price, expiry, date), spoken language, `heard_roman` and confidence. Go validates dates once there.
   - The product list is never in the prompt, because Groq's free tier is about 8K tokens a minute.
   - `intent.CachedParser` (in memory, 1,000 entries) shares parses across shops, keyed by date and normalised text. It never caches follow-ups, errors, parses under 0.7 confidence, or parses with an unknown step. A cache hit still counts against the LLM quota.
   - Token usage is logged per call as "llm usage".
   - With no key it uses `NoKeyParser`, which leads to a `key_missing` reply.
3. `internal/command`:
   - matches `product_text` with `internal/match` (aliases, Roman-Hindi spelling loosening, edit distance; one match, ambiguous, or not found);
   - converts quantities to base units;
   - answers question steps from the store plus `internal/insight`;
   - collects change steps (sale, received, discard) into `ledger.Step`s, previews them with `ledger.Apply`, writes one `pending` row holding the steps, and returns one `confirm` reply (answers first, then the changes);
   - anything said but not used goes in `Reply.Notes`, so nothing is dropped silently;
   - low confidence (below 0.7) still builds the pending change, but the card asks "Kya aapne '…' kaha?" (`Reply.Unsure`) and nothing changes until Yes;
   - look-alike quantities (13–19 and 30–90, `command/numbers.go`) add `Reply.Checks`. These are shown large ("15, not 50") and also spoken with number words;
   - a delivery whose cost is above its MRP or rate is refused with "was that the total?". This happens when a total price was taken as the price per unit, which made every sale show as a loss;
   - the `ack` action ("theek hai", "maine order kar diya") gets a short reply and never repeats the last answer. Ordering from a supplier is not a delivery.
   - **Follow-ups:** the client sends the previous exchange (`earlier: {said, reply}`, or the `earlier_said` and `earlier_reply` form fields for voice) when it is under 10 minutes old. `intent` puts it in the user message as "Earlier:" and "Assistant:" before "Command:", each side clipped to 240 runes. `heard_roman` is stripped of the date line and the "Command:" label.
4. `POST /api/pending/{id}/confirm` replays the steps with `ledger.Apply` on freshly loaded stock and saves batches and `movements` in one transaction. If stock changed in between and a step no longer fits, nothing is applied. A confirmed row is kept for 24 hours (`confirmed_at`), so a retried Yes after a lost reply answers "already saved" and is never applied twice. The client only ever sends a pending id, never stock numbers.

**Undo** (`POST /api/pending/{id}/undo`, `store.UndoWindow` = 10 minutes):
- Each movement stores the `pending_id` it came from. The pending row stores the product MRP and cost a delivery replaced (`defaults`).
- Undo reverses every movement of the change with an `undo` movement (`undo_of`), and puts MRP and cost back only if nothing changed them since. All or nothing.
- Undo is refused when:
  - the window has passed;
  - the change was already undone;
  - stock it added has been used since (`StockUsedError`);
  - the role couldn't have made the change (a helper undoing a delivery).
- Undone movements stay on Today, marked, and are left out of totals and of sales speed (`isUndone` in `store/history.go`).

**Weekly count** (`GET /api/recount`, `POST /api/products/{id}/count`, owner only):
- Up to 8 fast sellers not counted in 7 days (`products.counted_on`) are listed.
- `ledger.Recount` sets the counted total. A shortage is taken in sell order, then from expired stock (likely unrecorded sales). A surplus goes to the newest sellable batch, or a new batch at the product defaults.
- Each difference is logged as an `edit` movement.

**Nicknames** (`/api/nicknames`, owner only to add or remove):
- They are `aliases` rows with source `owner`.
- A nickname that `match.Find` already resolves is refused with the product it means, so commands never become ambiguous silently.
- The reply language (`PATCH /api/settings`) can be changed by either role.

**Voice** (`POST /api/voice`, `POST /api/speak`):
- `internal/speech` has the providers behind two interfaces, `Transcriber` and `Speaker`. Sarvam does STT (`saaras:v4`, mode `codemix`, with product names as `keyterms`) and TTS (`bulbul:v4-flash`, mp3). `speech.Chain` falls back from Sarvam STT to Groq Whisper when Sarvam is missing or busy. Provider errors map to `ErrKeyNotSet`, `ErrBadKey`, `ErrBusy` (with retry-after) and `ErrNothingHeard`, and each has a reply template.
- `intent.VoiceParser` is the one "voice → intent" interface. Today it is `intent.Pipeline` (STT, then the text parser). An audio-in model can replace it without touching `command`.
- `command.Service.RunVoice` takes the STT and LLM quota, transcribes, and then answers exactly like a typed command. `/api/voice` takes a multipart `audio` field of at most 2 MB and returns `{transcript, reply}`.
- `/api/speak` takes `{text, lang}` (at most 600 runes) and returns mp3. It returns 204 when there is no Sarvam key or the TTS quota is used up, and the browser then speaks with its own voice.
- `internal/quota` caps provider calls per shop per day (LLM 100, STT 60, TTS 40) and in total per day (`DAILY_LLM_CALLS`, `DAILY_STT_CALLS`, `DAILY_TTS_CALLS`). Counts are in the `usage` table and kept for 2 days.
- `/api/session` reports `voice_ready` and `tts_ready`. With no speech key the mic is hidden and a notice says why.

**Batches and the ledger.** Stock is the sum of a product's `batches` (qty, MRP, cost, expiry); there is no stock column. `internal/ledger` is pure:
- a delivery merges into the batch with the same MRP, cost and expiry;
- a sale takes from batches first-expiry-first, never from expired ones, and is refused above a pack's printed MRP;
- a discard takes expired batches first.
Loose goods (kg, L) have one shop rate instead of a printed MRP. Dates use a fixed IST zone (`model.ShopZone`), because the Alpine image has no tzdata.

**Insights.** `internal/insight` computes sales speed (last 14 days), reorder, expiry risk (remove, discount, return, sell first), dead stock and the day summary from real data. All thresholds are named constants there. `command.Service.Insights` renders them in English for `GET /api/insights`.

**Replies.** Every user-facing sentence is a template in `internal/command/templates.go`, with three forms: English, Hindi in Roman script (`display`) and Hindi in Devanagari (`speech`). The LLM never writes reply text. A `Reply` carries `retry` and `retry_after_sec` when the provider is busy, and the frontend shows a retry button.

**Units.** Stock is stored as whole base units: grams for kg/g, ml for l/ml, a count otherwise. The API sends display units (kg, L, packets). Conversions are `model.Unit.BaseFactor` and `toDisplay`/`toBase` in `internal/api/products.go`.

**Seed data.** `internal/store/seed.go`, with dates relative to the shop's creation day and 28 days of generated past sales. The demo lines depend on it: Sugar is 25 kg, Parle-G is 48 packets, and 5 items start low. Maggi has only old-MRP (₹14) stock, Lays has an expired batch, Bread needs a discount, Butter can be returned, and Harpic and Candles are dead stock.

**Role.** The frontend sends `X-Role: owner|helper`, and a missing header means helper. Only the owner may edit products and batches, count stock, and add or remove nicknames. `command` refuses a helper's delivery or priced sale before any pending row exists. This is a mode switch, not security.

**Frontend.** In `frontend/src`:
- `api/` has the typed client, the TanStack Query hooks, and `types.ts`, which mirrors the Go JSON.
- `components/MicButton.tsx` is hold-to-talk (pointer or Space/Enter held), from 0.6 s up to 15 s; sliding more than 80px away cancels. It stops any reply being spoken before recording, and reports the time, `Recording.level()` and the cancel state to Home's listening panel. `voice/recorder.ts` wraps MediaRecorder and checks support (https, getUserMedia), with an `AnalyserNode` for the level meter. Where MediaRecorder is missing (Chrome and in-app browsers on iPhone) it records with Web Audio and sends 16 kHz WAV. `voice/player.ts` plays the server's mp3, falls back to `speechSynthesis`, and unlocks iOS audio with a silent WAV on the first press. Spoken commands get spoken replies, and every reply card has a speaker button.
- `components/Sheet.tsx` is the one modal `<dialog>`: a bottom sheet on phones and tablets, a right-hand sheet from `lg`. Its inner list is the only allowed inner scroll.
- `components/Attention.tsx` has the bell with its sheet and `AttentionPanel`, the always-visible list on wide screens. Items link to `/inventory?q=<product>`.
- `components/TodayStrip.tsx` is the Home summary; `components/ProductSheet.tsx` is the Inventory product sheet with the batch and price forms. Inventory keeps its search and filter in `?q=` and `?filter=`.
- `chat.ts` holds the Home chat outside React state, so switching tabs keeps it (and its Undo). It is memory only.
- `components/ReplyCard.tsx` shows one exchange: the unsure header, number checks, items, notes, then Yes/No → saved → Undo in place.
- `pages/`:
  - Home: the chat, and the attention panel on `xl`;
  - Inventory: filter chips, product rows and the count bar;
  - Count: the weekly shelf count;
  - Today: totals and changes, with Undo;
  - Settings.
- `vite.config.ts` proxies `/api` to `API_URL`, defaulting to http://localhost:8080.
- UI labels are in `strings.ts` and are written in plain English. The roles are "Owner" and "Helper". Hinglish appears only in replies to Hinglish commands and in the example commands. The owner asked for this explicitly, so don't put Hindi words into labels.
- `1rem` is 18px (`index.css`), so `min-h-14` buttons are 63px.
- `App` waits for `/api/session` before rendering pages, so the shop cookie exists before parallel requests.
