import type { Role } from "../api/types";
import { setRole, useRole } from "../role";
import { ui } from "../strings";

const options: { role: Role; label: string }[] = [
  { role: "owner", label: ui.owner },
  { role: "helper", label: ui.helper },
];

const selectedText: Record<Role, string> = { owner: "text-brand", helper: "text-helper" };

/** Owner/Helper switch, on the coloured header or sidebar. */
export function RoleSwitch({ wide = false }: { wide?: boolean }) {
  const role = useRole();
  return (
    <div
      role="radiogroup"
      aria-label={ui.roleLabel}
      className={`grid grid-cols-2 rounded-xl bg-black/20 ${wide ? "w-full p-1" : "p-0.5"}`}
    >
      {options.map((o) => (
        <button
          key={o.role}
          type="button"
          role="radio"
          aria-checked={role === o.role}
          onClick={() => setRole(o.role)}
          className={`rounded-lg px-2.5 font-semibold transition-colors sm:px-3 ${wide ? "min-h-12" : "min-h-11"} ${
            role === o.role ? `bg-paper shadow-sm ${selectedText[o.role]}` : "text-brand-ink/90 hover:bg-white/10"
          }`}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}
