import { api } from "../api/client";
import type { Reply } from "../api/types";

// Speaks replies: the server's voice (Sarvam) when it has one, otherwise
// the browser's own speech. One reply plays at a time.

const audio = new Audio();
let objectUrl: string | null = null;

// Silent WAV used to unlock audio playback on iOS, which only lets an
// element play after it has been started inside a tap.
const wavHeaderBytes = 44;
const silentSamples = 8;
const sampleRate = 8000;

function silentWav(): string {
  const dataBytes = silentSamples * 2;
  const buf = new DataView(new ArrayBuffer(wavHeaderBytes + dataBytes));
  const ascii = (offset: number, s: string) => [...s].forEach((c, i) => buf.setUint8(offset + i, c.charCodeAt(0)));
  ascii(0, "RIFF");
  buf.setUint32(4, wavHeaderBytes - 8 + dataBytes, true);
  ascii(8, "WAVE");
  ascii(12, "fmt ");
  buf.setUint32(16, 16, true); // fmt chunk size
  buf.setUint16(20, 1, true); // PCM
  buf.setUint16(22, 1, true); // mono
  buf.setUint32(24, sampleRate, true);
  buf.setUint32(28, sampleRate * 2, true); // byte rate
  buf.setUint16(32, 2, true); // block align
  buf.setUint16(34, 16, true); // bits per sample
  ascii(36, "data");
  buf.setUint32(40, dataBytes, true);
  return URL.createObjectURL(new Blob([buf], { type: "audio/wav" }));
}

let unlocked = false;

/** Call inside a tap or press, before the first reply is spoken. */
export function unlockAudio(): void {
  if (unlocked) return;
  unlocked = true;
  audio.src = silentWav();
  audio.play().catch(() => {
    unlocked = false;
  });
}

/** Stops any reply being spoken, e.g. before recording so it isn't picked up. */
export function stopSpeaking(): void {
  audio.pause();
  if (objectUrl) {
    URL.revokeObjectURL(objectUrl);
    objectUrl = null;
  }
  if ("speechSynthesis" in window) window.speechSynthesis.cancel();
}

/** Speaks a reply with the server voice, or the browser's when that isn't available. */
export async function speakReply(reply: Reply): Promise<void> {
  stopSpeaking();
  try {
    const clip = await api.speak(reply.speech, reply.lang);
    if (clip) {
      objectUrl = URL.createObjectURL(clip);
      audio.src = objectUrl;
      await audio.play();
      return;
    }
  } catch {
    // Network or autoplay problem: fall back to the browser's voice below.
  }
  browserSpeak(reply);
}

const bcp47 = { hi: "hi-IN", en: "en-IN" } as const;

function browserSpeak(reply: Reply): void {
  if (!("speechSynthesis" in window)) return;
  const voices = window.speechSynthesis.getVoices();
  const wanted = bcp47[reply.lang];
  const voice = voices.find((v) => v.lang === wanted) ?? voices.find((v) => v.lang.startsWith(reply.lang));
  const u = new SpeechSynthesisUtterance();
  if (voice) {
    u.voice = voice;
    u.lang = voice.lang;
    u.text = reply.speech;
  } else {
    // No Hindi voice on this device: an Indian-English voice reads the Roman-script text instead.
    u.lang = bcp47.en;
    u.text = reply.display;
  }
  window.speechSynthesis.speak(u);
}
