import { useEffect, useRef, type ReactNode } from "react";
import { ui } from "../strings";
import { CloseIcon } from "./Icons";

interface Props {
  title: ReactNode;
  /** An accessible name when the title is not plain text. */
  label: string;
  onClose: () => void;
  /** The body; a function gets close(), e.g. to close before navigating. */
  children: ReactNode | ((close: () => void) => ReactNode);
}

/**
 * A modal sheet: slides up from the bottom on phones and tablets (where the
 * thumb is), and in from the right on laptops. A modal <dialog> traps focus
 * and closes on Escape, the back gesture or a tap on the backdrop.
 */
export function Sheet({ title, label, onClose, children }: Props) {
  const ref = useRef<HTMLDialogElement>(null);

  useEffect(() => {
    ref.current?.showModal();
  }, []);

  const close = () => ref.current?.close();

  return (
    <dialog
      ref={ref}
      aria-label={label}
      onClose={onClose}
      onClick={(e) => e.target === ref.current && close()}
      className="m-0 mt-auto w-full max-w-none animate-sheet-up rounded-t-3xl bg-paper p-0 text-ink shadow-sheet backdrop:bg-ink/50 lg:mt-0 lg:ml-auto lg:h-dvh lg:max-h-none lg:max-w-md lg:animate-sheet-in lg:rounded-none"
    >
      <div className="flex max-h-[88dvh] flex-col lg:h-dvh lg:max-h-none">
        <span aria-hidden="true" className="mx-auto mt-2 h-1.5 w-10 shrink-0 rounded-full bg-field/40 lg:hidden" />
        <header className="flex shrink-0 items-start justify-between gap-3 px-4 pt-2 pb-2 lg:pt-5">
          <div className="min-w-0 pt-1">{title}</div>
          <button
            type="button"
            onClick={close}
            aria-label={ui.close}
            className="flex size-12 shrink-0 items-center justify-center rounded-xl bg-tint hover:bg-line"
          >
            <CloseIcon />
          </button>
        </header>
        {/* overscroll-contain: reaching the end doesn't scroll the page behind. */}
        <div className="flex-1 overflow-y-auto overscroll-contain px-4 pt-2 pb-[calc(1.25rem+env(safe-area-inset-bottom))]">
          {typeof children === "function" ? children(close) : children}
        </div>
      </div>
    </dialog>
  );
}
