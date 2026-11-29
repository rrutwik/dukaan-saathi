import { useState, type FormEvent } from "react";
import { ApiError } from "../api/client";
import { useAddNickname, useDeleteNickname, useNicknames, useProducts, useSession, useSetReplyLanguage } from "../api/hooks";
import type { ReplyLanguage } from "../api/types";
import { useRole } from "../role";
import { replyLanguageLabel, ui } from "../strings";

const languages: ReplyLanguage[] = ["same_as_spoken", "hi", "en"];

// httpConflict: the nickname already means a product; the server says which.
const httpConflict = 409;

export function Settings() {
  return (
    <div className="flex-1 overflow-y-auto">
      <div className="mx-auto flex max-w-3xl flex-col gap-8 px-4 py-5 lg:px-8">
        <h1 className="font-display text-3xl font-bold">{ui.settingsTitle}</h1>
        <ReplyLanguageSection />
        <NicknamesSection />
        <VoiceSection />
      </div>
    </div>
  );
}

function Section({ title, hint, children }: { title: string; hint?: string; children: React.ReactNode }) {
  return (
    <section>
      <h2 className="text-xl font-bold">{title}</h2>
      {hint && <p className="mt-0.5 max-w-prose text-muted">{hint}</p>}
      <div className="mt-3">{children}</div>
    </section>
  );
}

function ReplyLanguageSection() {
  const session = useSession();
  const set = useSetReplyLanguage();
  const current = session.data?.reply_language;

  return (
    <Section title={ui.replyLanguageTitle} hint={ui.replyLanguageHint}>
      <div role="radiogroup" aria-label={ui.replyLanguageTitle} className="grid gap-2 sm:grid-cols-3">
        {languages.map((l) => {
          const on = current === l;
          return (
            <button
              key={l}
              type="button"
              role="radio"
              aria-checked={on}
              disabled={set.isPending}
              onClick={() => set.mutate(l)}
              className={`flex min-h-14 flex-col items-start rounded-2xl border-2 px-4 py-3 text-left ${
                on ? "border-brand bg-brand-soft" : "border-line bg-paper hover:border-line-strong"
              }`}
            >
              <span className="flex items-center gap-2 text-lg font-bold">
                <span
                  aria-hidden="true"
                  className={`flex size-5 items-center justify-center rounded-full border-2 ${on ? "border-brand" : "border-line-strong"}`}
                >
                  {on && <span className="size-2.5 rounded-full bg-brand" />}
                </span>
                {replyLanguageLabel[l].title}
              </span>
              <span className="text-muted">{replyLanguageLabel[l].hint}</span>
            </button>
          );
        })}
      </div>
      {set.isError && (
        <p className="mt-2 font-semibold text-danger" role="alert">
          {ui.saveFailed}
        </p>
      )}
      <p className="mt-3 text-muted">{ui.comingSoon}</p>
    </Section>
  );
}

function NicknamesSection() {
  const role = useRole();
  const isOwner = role === "owner";
  const nicknames = useNicknames();
  const remove = useDeleteNickname();

  return (
    <Section title={ui.nicknamesTitle} hint={ui.nicknamesHint}>
      {nicknames.data?.length === 0 && <p className="text-muted">{ui.nicknamesNone}</p>}
      {nicknames.data && nicknames.data.length > 0 && (
        <ul className="divide-y divide-line overflow-hidden rounded-2xl border border-line bg-paper">
          {nicknames.data.map((n) => (
            <li key={n.id} className="flex items-center justify-between gap-3 px-4 py-2.5">
              <p className="min-w-0">
                <span className="text-lg font-semibold">“{n.alias}”</span>
                <span className="text-muted"> = {n.product}</span>
              </p>
              {isOwner && (
                <button
                  type="button"
                  disabled={remove.isPending}
                  onClick={() => remove.mutate(n.id)}
                  aria-label={ui.nicknameRemove(n.alias)}
                  className="min-h-11 shrink-0 rounded-xl px-3 font-semibold text-danger hover:bg-danger-bg disabled:opacity-50"
                >
                  {ui.remove}
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
      {isOwner ? <AddNickname /> : <p className="mt-3 text-muted">{ui.nicknamesOwnerOnly}</p>}
    </Section>
  );
}

function AddNickname() {
  const products = useProducts("");
  const add = useAddNickname();
  const [productId, setProductId] = useState("");
  const [alias, setAlias] = useState("");

  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    if (!productId || alias.trim() === "") return;
    add.mutate({ productId: Number(productId), alias }, { onSuccess: () => setAlias("") });
  };

  const err = add.error;
  const message = err ? (err instanceof ApiError && err.status === httpConflict ? err.message : ui.saveFailed) : null;
  const field =
    "min-h-14 w-full rounded-xl border-2 border-line-strong bg-paper px-3 text-lg focus:border-ink focus:outline-none";

  return (
    <form onSubmit={onSubmit} className="mt-4 grid gap-3 rounded-2xl border border-line bg-paper p-4 sm:grid-cols-2">
      <label className="flex flex-col gap-1 font-medium">
        {ui.nicknameProduct}
        <select required value={productId} onChange={(e) => setProductId(e.target.value)} className={field}>
          <option value="">{ui.nicknameChoose}</option>
          {products.data?.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </select>
      </label>
      <label className="flex flex-col gap-1 font-medium">
        {ui.nicknameName}
        <input
          required
          value={alias}
          onChange={(e) => setAlias(e.target.value)}
          placeholder={ui.nicknamePlaceholder}
          autoComplete="off"
          className={`${field} placeholder:text-muted`}
        />
      </label>
      {message && (
        <p className="font-semibold text-danger sm:col-span-2" role="alert">
          {message}
        </p>
      )}
      <button
        type="submit"
        disabled={add.isPending}
        className="min-h-14 rounded-xl bg-brand px-5 text-lg font-bold text-brand-ink disabled:opacity-60 sm:col-span-2 sm:justify-self-start"
      >
        {ui.nicknameAdd}
      </button>
    </form>
  );
}

function VoiceSection() {
  const session = useSession();
  const s = session.data;
  if (!s) return null;
  return (
    <Section title={ui.voiceTitle}>
      <ul className="flex flex-col gap-1 text-lg">
        <li>{s.voice_ready ? ui.voiceOn : ui.voiceOff}</li>
        <li className="text-muted">{s.tts_ready ? ui.voiceServer : ui.voiceBrowser}</li>
      </ul>
    </Section>
  );
}
