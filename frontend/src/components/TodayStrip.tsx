import type { ReactNode } from "react";
import { Link } from "react-router";
import { useSession, useToday } from "../api/hooks";
import { rupees, ui } from "../strings";

const tile = "surface flex min-w-0 flex-col items-start gap-0.5 rounded-2xl px-3 py-2.5 text-left";

/**
 * The shop at a glance, at the top of Home: money in today (opens Today),
 * and how many items are low or expiring (each asks its question).
 */
export function TodayStrip({ onAsk }: { onAsk: (command: string) => void }) {
  const today = useToday();
  const session = useSession();
  const s = session.data;

  return (
    <div className="grid grid-cols-3 gap-2">
      <Link to="/today" className={tile}>
        <Figure>{today.data ? rupees(today.data.revenue_paise) : "…"}</Figure>
        <Label>{ui.todayMoney}</Label>
      </Link>
      <button type="button" onClick={() => onAsk(ui.askLow)} className={tile}>
        <Figure tone={s && s.low_stock_count > 0 ? "text-low" : ""}>{s?.low_stock_count ?? "…"}</Figure>
        <Label>{ui.todayLow}</Label>
      </button>
      <button type="button" onClick={() => onAsk(ui.askExpiring)} className={tile}>
        <Figure tone={s && s.expiring_count > 0 ? "text-warn" : ""}>{s?.expiring_count ?? "…"}</Figure>
        <Label>{ui.todayExpiring}</Label>
      </button>
    </div>
  );
}

function Figure({ children, tone = "" }: { children: ReactNode; tone?: string }) {
  return <span className={`num max-w-full truncate text-2xl font-extrabold ${tone}`}>{children}</span>;
}

function Label({ children }: { children: ReactNode }) {
  return <span className="text-sm text-muted">{children}</span>;
}
