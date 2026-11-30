import { useEffect, useRef, useState, type KeyboardEvent, type PointerEvent } from "react";
import { ui } from "../strings";
import { stopSpeaking, unlockAudio } from "../voice/player";
import { MicIcon } from "./Icons";
import { maxClipMs, MicError, minClipMs, startRecording, type Recording } from "../voice/recorder";

// tickMs refreshes the timer and the level meter (about 12 times a second).
const tickMs = 80;
// slideCancelPx: dragging the finger this far from where it pressed cancels the clip.
const slideCancelPx = 80;
// vibrateMs: a short buzz when recording starts and when it is sent (Android only).
const vibrateMs = 15;

export type MicProblem = "blocked" | "missing" | "short" | "cancelled";

/** What the composer shows while the mic is held. */
export interface RecordingState {
  ms: number;
  level: number; // 0 to 1
  cancelling: boolean; // the finger slid away: letting go throws the clip away
}

interface Props {
  onClip: (clip: Blob) => void;
  onProblem: (p: MicProblem) => void;
  /** Called on every tick while recording, and with null when it ends. */
  onRecording: (state: RecordingState | null) => void;
  /** "lg" is the big centre mic on phones; "md" sits beside the text box. */
  size?: "lg" | "md";
}

const sizeClass = { lg: "size-20", md: "size-16" };
const iconClass = { lg: "size-9", md: "size-8" };

function buzz() {
  if ("vibrate" in navigator) navigator.vibrate(vibrateMs);
}

/**
 * Hold to talk, like a WhatsApp voice note: press and hold, speak, release
 * to send, or slide away first to cancel. Recording stops by itself at
 * maxClipMs. Space or Enter held down works the same way from a keyboard.
 */
export function MicButton({ onClip, onProblem, onRecording, size = "lg" }: Props) {
  const [recording, setRecording] = useState(false);
  const [cancelling, setCancelling] = useState(false);
  const held = useRef(false);
  const rec = useRef<Recording | null>(null);
  const startedAt = useRef(0);
  const pressAt = useRef<{ x: number; y: number } | null>(null);
  const cancel = useRef(false);
  const timer = useRef<number | undefined>(undefined);
  const limit = useRef<number | undefined>(undefined);

  const clearTimers = () => {
    window.clearInterval(timer.current);
    window.clearTimeout(limit.current);
  };
  useEffect(
    () => () => {
      clearTimers();
      rec.current?.cancel();
    },
    [],
  );

  const report = () => {
    const r = rec.current;
    if (r) onRecording({ ms: Date.now() - startedAt.current, level: r.level(), cancelling: cancel.current });
  };

  const finish = async () => {
    const r = rec.current;
    if (!r) return;
    rec.current = null;
    clearTimers();
    setRecording(false);
    setCancelling(false);
    onRecording(null);
    if (cancel.current) {
      r.cancel();
      onProblem("cancelled");
      return;
    }
    if (Date.now() - startedAt.current < minClipMs) {
      r.cancel();
      onProblem("short");
      return;
    }
    buzz();
    onClip(await r.stop());
  };

  const press = async () => {
    if (held.current) return;
    held.current = true;
    cancel.current = false;
    unlockAudio();
    stopSpeaking(); // never record the assistant's own voice
    let r: Recording;
    try {
      r = await startRecording();
    } catch (err) {
      held.current = false;
      onProblem(err instanceof MicError ? err.reason : "blocked");
      return;
    }
    if (!held.current) {
      // Released before the mic opened (often the first-time permission prompt).
      r.cancel();
      onProblem("short");
      return;
    }
    rec.current = r;
    startedAt.current = Date.now();
    setRecording(true);
    buzz();
    report();
    timer.current = window.setInterval(report, tickMs);
    limit.current = window.setTimeout(() => {
      held.current = false;
      void finish();
    }, maxClipMs);
  };

  const release = () => {
    if (!held.current) return;
    held.current = false;
    pressAt.current = null;
    void finish();
  };

  const onPointerDown = (e: PointerEvent<HTMLButtonElement>) => {
    e.preventDefault();
    e.currentTarget.setPointerCapture(e.pointerId); // keep the press while the finger moves
    pressAt.current = { x: e.clientX, y: e.clientY };
    void press();
  };
  const onPointerMove = (e: PointerEvent<HTMLButtonElement>) => {
    const at = pressAt.current;
    if (!at || !held.current) return;
    const away = Math.hypot(e.clientX - at.x, e.clientY - at.y) > slideCancelPx;
    if (away !== cancel.current) {
      cancel.current = away;
      setCancelling(away);
      report();
    }
  };
  const onKeyDown = (e: KeyboardEvent<HTMLButtonElement>) => {
    if ((e.key === " " || e.key === "Enter") && !e.repeat) {
      e.preventDefault();
      void press();
    }
  };
  const onKeyUp = (e: KeyboardEvent<HTMLButtonElement>) => {
    if (e.key === " " || e.key === "Enter") release();
  };

  const look = !recording
    ? "bg-mic text-ink shadow-[inset_0_0_0_3px_var(--color-mic-deep),0_4px_0_var(--color-mic-deep),0_10px_24px_rgb(184_132_0/0.28)] hover:brightness-105 active:translate-y-0.5"
    : cancelling
      ? "bg-muted text-white ring-8 ring-muted/20"
      : "scale-105 bg-danger text-white ring-[12px] ring-danger/15";

  return (
    <button
      type="button"
      aria-label={ui.micLabel}
      aria-pressed={recording}
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={release}
      onPointerCancel={release}
      onKeyDown={onKeyDown}
      onKeyUp={onKeyUp}
      onContextMenu={(e) => e.preventDefault()}
      className={`flex shrink-0 touch-none items-center justify-center rounded-full transition-transform select-none [-webkit-touch-callout:none] ${sizeClass[size]} ${look}`}
    >
      <MicIcon className={iconClass[size]} />
    </button>
  );
}
