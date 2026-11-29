import { NavLink } from "react-router";
import type { Role } from "../api/types";
import { useRole } from "../role";
import { ui } from "../strings";
import { BoxIcon, ChatIcon, GearIcon, ReceiptIcon } from "./Icons";

export const navLinks = [
  { to: "/", label: ui.navHome, Icon: ChatIcon },
  { to: "/inventory", label: ui.navInventory, Icon: BoxIcon },
  { to: "/today", label: ui.navToday, Icon: ReceiptIcon },
  { to: "/settings", label: ui.navSettings, Icon: GearIcon },
];

const activeText: Record<Role, string> = { owner: "text-brand", helper: "text-helper" };
const activeBar: Record<Role, string> = { owner: "bg-brand", helper: "bg-helper" };

/** Phone and tablet tabs, at the bottom where the thumb is. Laptops use the Sidebar. */
export function BottomNav() {
  const role = useRole();
  return (
    <nav aria-label={ui.navLabel} className="border-t border-line bg-paper pb-[env(safe-area-inset-bottom)] lg:hidden">
      <ul className="mx-auto grid max-w-3xl grid-cols-4">
        {navLinks.map(({ to, label, Icon }) => (
          <li key={to}>
            <NavLink
              to={to}
              end={to === "/"}
              className={({ isActive }) =>
                `relative flex min-h-16 flex-col items-center justify-center gap-0.5 font-semibold ${
                  isActive ? activeText[role] : "text-muted"
                }`
              }
            >
              {({ isActive }) => (
                <>
                  {isActive && <span aria-hidden="true" className={`absolute top-0 h-1 w-10 rounded-b ${activeBar[role]}`} />}
                  <Icon className="size-6" />
                  <span className="text-[0.85rem] leading-none">{label}</span>
                </>
              )}
            </NavLink>
          </li>
        ))}
      </ul>
    </nav>
  );
}
