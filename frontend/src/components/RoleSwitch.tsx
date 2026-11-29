import type { Role } from "../api/types";
import { setRole, useRole } from "../role";
import { ui } from "../strings";

const options: { role: Role; label: string }[] = [
  { role: "owner", label: ui.owner },
  { role: "helper", label: ui.helper },
];

export function RoleSwitch() {
  const role = useRole();
  return (
    <div role="radiogroup" aria-label={ui.roleLabel} className="flex rounded-xl bg-white/15 p-1">
      {options.map((o) => (
        <button
          key={o.role}
          type="button"
          role="radio"
          aria-checked={role === o.role}
          onClick={() => setRole(o.role)}
          className={`min-h-14 rounded-lg px-3 font-semibold ${
            role === o.role ? `bg-paper ${o.role === "helper" ? "text-helper" : "text-brand"}` : "text-brand-ink"
          }`}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}
