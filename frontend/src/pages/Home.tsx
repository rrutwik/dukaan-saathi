import { useEffect, useRef, useState, type FormEvent } from "react";
import { ApiError, api, type Earlier } from "../api/client";
import { useSession, useStockChanged } from "../api/hooks";
import type { Reply } from "../api/types";
import { newEntryId, patchEntry, updateEntries, useEntries } from "../chat";
import { AttentionPanel } from "../components/Attention";
import { ChevronRightIcon, KeyboardIcon, SendIcon } from "../components/Icons";
import { MicButton, type MicProblem, type RecordingState } from "../components/MicButton";
import { ReplyCard, undoDeadline, type Entry, type Resolution, type Runner } from "../components/ReplyCard";
import { TodayStrip } from "../components/TodayStrip";
import { getRole } from "../role";
import { ui } from "../strings";
import { speakReply } from "../voice/player";
import { maxClipMs, micSupport } from "../voice/recorder";

// msPerSecond converts the recording timer.
const msPerSecond = 1000;
// followUpMs: the previous exchange is sent as context only if this recent,
// so "5" right after "How much?" is understood but an old chat isn't dragged in.
const followUpMs = 10 * 60 * msPerSecond;
// meterShape: each bar's share of the level, so the meter looks like a voice, not a block.
const meterShape = [0.35, 0.7, 1, 0.55, 0.85, 0.45, 0.25];
// meterMinPx and meterMaxPx: a bar's height when silent and at full level.
const meterMinPx = 6;
const meterMaxPx = 44;

function failureText(err: unknown): string {
  return err instanceof ApiError && err.status === 0 ? ui.networkError : ui.serverError;
}

function clock(ms: number): string {
  const s = Math.floor(ms / msPerSecond);
  return `0:${String(s).padStart(2, "0")}`;
}

const problemText: Record<MicProblem, string> = {
  blocked: ui.micBlocked,
  missing: ui.micMissing,
  short: ui.micShort,
  cancelled: ui.voiceCancelled,
};

/** The last exchange, for follow-ups: what was said and the latest reply to it. */
function earlierFrom(entries: Entry[]): Earlier | undefined {
  const last = entries.at(-1);
  if (!last || last.state !== "done" || !last.reply || Date.now() - last.at > followUpMs) return undefined;
  const r = last.resolution;
  const reply = r?.undo?.reply ?? r?.reply ?? last.reply;
  return { said: last.said, reply: reply.display };
}

export function Home() {
  const entries = useEntries();
  const [text, setText] = useState("");
  const [rec, setRec] = useState<RecordingState | null>(null);
  const [hint, setHint] = useState<string | null>(null);
  // Phones start with the big mic; the keyboard button switches to typing.
  const [typing, setTyping] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const stockChanged = useStockChanged();
  const session = useSession();

  // Why there is no mic, if there isn't one. The text box always works.
  const support = micSupport();
  const noMic =
    support === "insecure"
      ? ui.micInsecure
      : support === "unsupported"
        ? ui.micUnsupported
        : session.data && !session.data.voice_ready
          ? ui.voiceKeyMissing
          : null;
  const voiceOk = !noMic;
  // The big-mic layout on phones and tablets; laptops always show the text box.
  const voiceLayout = voiceOk && !typing;

  // Follow the conversation: scroll the page to the newest card when one is
  // added or its state changes, but not on every small update (so reading an
  // older card isn't interrupted by, say, an Undo timer).
  const last = entries.at(-1);
  const lastKey = `${entries.length}:${last?.state}:${last?.resolution?.state}:${last?.resolution?.undo?.state}`;
  useEffect(() => {
    // The page's very end, where the composer sits right under the last card.
    const frame = requestAnimationFrame(() =>
      window.scrollTo({ top: document.documentElement.scrollHeight, behavior: "smooth" }),
    );
    return () => cancelAnimationFrame(frame);
  }, [lastKey]);

  const resolve = (id: number, change: Partial<Resolution>) =>
    updateEntries((prev) =>
      prev.map((e) => (e.id === id && e.resolution ? { ...e, resolution: { ...e.resolution, ...change } } : e)),
    );

  /** Runs a request as a new entry, or in place of an existing one on Retry. */
  const start = (said: string, run: Runner, voice: boolean, replaceId?: number) => {
    const id = replaceId ?? newEntryId();
    // Each message keeps the role it was sent in, so the shared chat shows who said what.
    const entry: Entry = { id, at: Date.now(), said, role: getRole(), voice, state: "loading", run };
    updateEntries((prev) => (replaceId ? prev.map((e) => (e.id === id ? entry : e)) : [...prev, entry]));
    setHint(null);
    run(id)
      .then((reply) => {
        patchEntry(id, { state: "done", reply });
        if (reply.kind === "answer") stockChanged();
        // Spoken commands get spoken replies; typed ones stay quiet (tap the speaker to hear).
        if (voice) void speakReply(reply);
      })
      .catch((err: unknown) => patchEntry(id, { state: "failed", failure: failureText(err) }));
  };

  const send = (command: string) => {
    const trimmed = command.trim();
    if (!trimmed) return;
    const earlier = earlierFrom(entries);
    start(trimmed, () => api.command(trimmed, earlier), false);
  };

  const sendVoice = (clip: Blob) => {
    const earlier = earlierFrom(entries);
    setTyping(false);
    start(
      ui.voiceSending,
      async (id) => {
        const v = await api.voice(clip, earlier);
        patchEntry(id, { said: v.transcript || ui.voiceNothing });
        return v.reply;
      },
      true,
    );
  };

  const onMicProblem = (p: MicProblem) => {
    setHint(problemText[p]);
    if (p === "blocked" || p === "missing") openKeyboard();
  };

  const openKeyboard = () => {
    setTyping(true);
    // After the text box is shown.
    requestAnimationFrame(() => input.current?.focus());
  };

  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    send(text);
    setText("");
  };

  /** Yes or No on a confirm card; the result replaces the buttons in the same card. */
  const answer = (entry: Entry, yes: boolean) => {
    const pendingId = entry.reply?.pending_id;
    if (!pendingId) return;
    patchEntry(entry.id, { resolution: { yes, state: "loading" } });
    (yes ? api.confirm(pendingId) : api.cancel(pendingId))
      .then((reply) => {
        patchEntry(entry.id, { resolution: { yes, state: "done", reply, undoUntil: undoDeadline(reply) } });
        if (yes) stockChanged();
        if (entry.voice) void speakReply(reply);
      })
      .catch((err: unknown) =>
        patchEntry(entry.id, { resolution: { yes, state: "failed", failure: failureText(err) } }),
      );
  };

  /** Undo on a saved card: the result shows under the saved line. */
  const undo = (entry: Entry) => {
    const pendingId = entry.reply?.pending_id;
    if (!pendingId) return;
    resolve(entry.id, { undo: { state: "loading" } });
    api
      .undo(pendingId)
      .then((reply) => {
        resolve(entry.id, { undo: { state: "done", reply } });
        stockChanged();
        if (entry.voice) void speakReply(reply);
      })
      .catch((err: unknown) => resolve(entry.id, { undo: { state: "failed", failure: failureText(err) } }));
  };

  const notice = hint ?? noMic;
  const showSmallMic = voiceOk && text.trim() === "";
  const bigMicLabel = rec ? (rec.cancelling ? ui.releaseToCancel : ui.releaseToSend) : ui.holdToSpeak;

  return (
    <div className="flex flex-1">
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-5 px-4 py-4 lg:px-8 lg:py-6">
          <TodayStrip onAsk={send} />
          {entries.length === 0 && <EmptyState typing={!voiceOk} onTry={send} />}
          <ul className="flex flex-col gap-5" aria-live="polite">
            {entries.map((e) => (
              <ReplyCard
                key={e.id}
                entry={e}
                onYes={(en) => answer(en, true)}
                onNo={(en) => answer(en, false)}
                onUndo={undo}
                onRetry={(en) => start(en.said, en.run, en.voice, en.id)}
                onSpeak={(r: Reply) => void speakReply(r)}
              />
            ))}
          </ul>
        </div>

        {/* Sticks above the bottom tabs (or the screen edge while typing) as the page scrolls. */}
        <div
          className={`sticky bottom-(--tabs-h) z-20 bg-paper shadow-[0_-1px_0_var(--color-line)] ${
            rec ? (rec.cancelling ? "border-t-3 border-muted" : "border-t-3 border-danger") : ""
          }`}
        >
          <div className="mx-auto max-w-3xl px-4 pt-3 pb-2.5 lg:px-8">
            {notice && !rec && (
              <p className="pb-2 text-center text-muted lg:text-left" role="status">
                {notice}
              </p>
            )}
            {rec && <Listening rec={rec} />}

            {/* Phones and tablets: the big mic in the middle, the keyboard beside it. */}
            <div
              className={`${voiceLayout ? "grid" : "hidden"} grid-cols-[3.5rem_minmax(0,1fr)_3.5rem] items-center lg:hidden`}
            >
              {rec ? (
                <span />
              ) : (
                <button
                  type="button"
                  onClick={openKeyboard}
                  aria-label={ui.typeInstead}
                  className="flex size-14 items-center justify-center rounded-2xl bg-tint"
                >
                  <KeyboardIcon className="size-7" />
                </button>
              )}
              <div className="flex flex-col items-center gap-1.5">
                <MicButton size="lg" onClip={sendVoice} onProblem={onMicProblem} onRecording={setRec} />
                <span className={`text-sm font-semibold ${rec ? "text-ink" : "text-muted"}`}>{bigMicLabel}</span>
              </div>
              <span />
            </div>

            {/* Typing: the text box with Send, and the mic beside it. Always shown on laptops. */}
            <form onSubmit={onSubmit} className={`${voiceLayout ? "hidden" : "flex"} items-center gap-3 lg:flex`}>
              <div className={`relative min-w-0 flex-1 ${rec ? "invisible" : ""}`}>
                <label htmlFor="command" className="sr-only">
                  {ui.inputLabel}
                </label>
                <input
                  id="command"
                  ref={input}
                  value={text}
                  onChange={(e) => setText(e.target.value)}
                  placeholder={ui.inputPlaceholder}
                  autoComplete="off"
                  enterKeyHint="send"
                  className="field min-h-14 rounded-2xl pr-14 pl-4"
                />
                {!showSmallMic && (
                  <button
                    type="submit"
                    aria-label={ui.send}
                    className="absolute top-1/2 right-1.5 flex size-11 -translate-y-1/2 items-center justify-center rounded-xl bg-ink text-white"
                  >
                    <SendIcon className="size-5" />
                  </button>
                )}
              </div>
              {showSmallMic && (
                <MicButton size="md" onClip={sendVoice} onProblem={onMicProblem} onRecording={setRec} />
              )}
            </form>
          </div>
        </div>
      </div>

      <div className="hidden w-96 shrink-0 xl:block">
        <div className="sticky top-0 flex h-dvh flex-col">
          <AttentionPanel />
        </div>
      </div>
    </div>
  );
}

/** The listening panel above the mic: status, timer, a live level meter and how to send or cancel. */
function Listening({ rec }: { rec: RecordingState }) {
  const tone = rec.cancelling ? "text-muted" : "text-danger";
  const bar = rec.cancelling ? "bg-muted" : "bg-danger";
  return (
    <div className="flex flex-col items-center gap-2 pb-3" role="status">
      <div className="flex w-full items-center justify-between">
        <span className={`flex items-center gap-2 font-bold ${tone}`}>
          <span aria-hidden="true" className={`size-3 rounded-full ${bar} ${rec.cancelling ? "" : "animate-pulse"}`} />
          {rec.cancelling ? ui.releaseToCancel : ui.listening}
        </span>
        <span className="num text-xl font-bold">
          {clock(rec.ms)} <span className="text-muted">/ {clock(maxClipMs)}</span>
        </span>
      </div>
      <div aria-hidden="true" className="flex h-12 items-center gap-1.5">
        {meterShape.map((share, i) => (
          <span
            key={i}
            className={`w-2 rounded-full transition-[height] duration-75 ${bar}`}
            style={{ height: meterMinPx + rec.level * share * (meterMaxPx - meterMinPx) }}
          />
        ))}
      </div>
      {!rec.cancelling && <p className="text-sm text-muted">{ui.slideToCancel}</p>}
    </div>
  );
}

/** First screen: how to start, in one line, and commands to try. */
function EmptyState({ typing, onTry }: { typing: boolean; onTry: (s: string) => void }) {
  return (
    <section className="flex flex-col gap-5 py-2">
      <div>
        <h1 className="font-display text-3xl leading-tight font-bold text-balance">
          {typing ? ui.emptyTitleTyping : ui.emptyTitle}
        </h1>
        <p className="mt-1 text-muted">{ui.emptyHint}</p>
      </div>
      <div>
        <p className="mb-2 text-sm font-semibold text-muted">{ui.tryThese}</p>
        <ul className="surface divide-y divide-line overflow-hidden">
          {ui.examples.map((ex) => (
            <li key={ex}>
              <button
                type="button"
                onClick={() => onTry(ex)}
                className="flex min-h-14 w-full items-center justify-between gap-3 px-4 text-left hover:bg-canvas"
              >
                {ex}
                <ChevronRightIcon className="size-5 shrink-0 text-muted" />
              </button>
            </li>
          ))}
        </ul>
      </div>
    </section>
  );
}
