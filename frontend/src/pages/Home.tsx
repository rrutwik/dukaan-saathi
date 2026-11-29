import { useEffect, useRef, useState, type FormEvent } from "react";
import { ApiError, api, type Earlier } from "../api/client";
import { useSession, useStockChanged } from "../api/hooks";
import type { Reply } from "../api/types";
import { newEntryId, patchEntry, updateEntries, useEntries } from "../chat";
import { AttentionPanel } from "../components/Attention";
import { SendIcon } from "../components/Icons";
import { MicButton, type MicProblem } from "../components/MicButton";
import { ReplyCard, undoDeadline, type Entry, type Resolution, type Runner } from "../components/ReplyCard";
import { getRole } from "../role";
import { ui } from "../strings";
import { speakReply } from "../voice/player";
import { maxClipMs, micSupport } from "../voice/recorder";

// msPerSecond converts the recording timer.
const msPerSecond = 1000;
// followUpMs: the previous exchange is sent as context only if this recent,
// so "5" right after "How much?" is understood but an old chat isn't dragged in.
const followUpMs = 10 * 60 * msPerSecond;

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
  const [recordingMs, setRecordingMs] = useState<number | null>(null);
  const [hint, setHint] = useState<string | null>(null);
  const listEnd = useRef<HTMLDivElement>(null);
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

  useEffect(() => {
    listEnd.current?.scrollIntoView({ behavior: "smooth", block: "end" });
  }, [entries]);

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
    if (p !== "short") input.current?.focus();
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

  const showMic = !noMic && text.trim() === "";
  const notice = hint ?? noMic;

  return (
    <div className="flex min-h-0 flex-1">
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex-1 overflow-y-auto">
          <div className="mx-auto flex min-h-full max-w-3xl flex-col px-4 py-5 lg:px-8">
            {entries.length === 0 && <EmptyState typing={Boolean(noMic)} onTry={send} />}
            <ul className="flex flex-col gap-6" aria-live="polite">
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
            <div ref={listEnd} />
          </div>
        </div>

        <div className="border-t border-line bg-paper">
          <div className="mx-auto max-w-3xl px-3 pt-2 pb-3 lg:px-8">
            {notice && (
              <p className="px-1 pb-2 text-muted" role="status">
                {notice}
              </p>
            )}
            <form onSubmit={onSubmit} className="flex items-center gap-3">
              {recordingMs !== null ? (
                <p className="flex min-h-14 flex-1 items-center gap-3 rounded-2xl bg-danger-bg px-4 text-lg font-semibold text-danger">
                  <span aria-hidden="true" className="size-3 animate-pulse rounded-full bg-danger" />
                  <span className="num text-xl">
                    {clock(recordingMs)} / {clock(maxClipMs)}
                  </span>
                  <span className="truncate font-normal">
                    {ui.listening} · {ui.releaseToSend}
                  </span>
                </p>
              ) : (
                <div className="relative flex min-w-0 flex-1">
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
                    className="min-h-14 w-full rounded-2xl border-2 border-line-strong bg-paper pr-14 pl-4 text-lg placeholder:text-muted focus:border-ink focus:outline-none"
                  />
                  {!showMic && (
                    <button
                      type="submit"
                      aria-label={ui.send}
                      className="absolute top-1/2 right-1.5 flex size-11 -translate-y-1/2 items-center justify-center rounded-xl bg-ink text-white"
                    >
                      <SendIcon className="size-5" />
                    </button>
                  )}
                </div>
              )}
              {showMic && <MicButton onClip={sendVoice} onProblem={onMicProblem} onRecording={setRecordingMs} />}
            </form>
          </div>
        </div>
      </div>

      <div className="hidden w-96 shrink-0 xl:flex xl:flex-col">
        <AttentionPanel />
      </div>
    </div>
  );
}

/** First screen: how to start, in one line, and commands to try. */
function EmptyState({ typing, onTry }: { typing: boolean; onTry: (s: string) => void }) {
  return (
    <section className="my-auto flex flex-col items-center py-8 text-center">
      <h1 className="max-w-md font-display text-3xl leading-tight font-bold sm:text-4xl">
        {typing ? ui.emptyTitleTyping : ui.emptyTitle}
      </h1>
      <p className="mt-2 max-w-md text-lg text-muted">{ui.emptyHint}</p>
      <p className="mt-8 font-semibold">{ui.tryThese}</p>
      <ul className="mt-3 flex max-w-xl flex-wrap justify-center gap-2">
        {ui.examples.map((ex) => (
          <li key={ex}>
            <button
              type="button"
              onClick={() => onTry(ex)}
              className="min-h-12 rounded-full border-2 border-line-strong bg-paper px-4 font-medium hover:border-ink"
            >
              {ex}
            </button>
          </li>
        ))}
      </ul>
    </section>
  );
}
