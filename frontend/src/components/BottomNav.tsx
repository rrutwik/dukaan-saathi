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
// The active tab's icon sits on a soft pill in the mode colour.
const activePill: Record<Role, string> = { owner: "bg-brand-soft", helper: "bg-helper-soft" };

/** Phone and tablet tabs, at the bottom where the thumb is. Laptops use the Sidebar. */
export function BottomNav() {
  const role = useRole();
  return (
    // Fixed, so it never scrolls away; main keeps --tabs-h free for it.
    // .bottom-tabs hides it while the command box has the keyboard (index.css).
    <nav
      aria-label={ui.navLabel}
      className="bottom-tabs fixed inset-x-0 bottom-0 z-30 border-t border-line bg-paper pb-[env(safe-area-inset-bottom)] lg:hidden"
    >
      <ul className="mx-auto grid max-w-3xl grid-cols-4">
        {navLinks.map(({ to, label, Icon }) => (
          <li key={to}>
            <NavLink
              to={to}
              end={to === "/"}
              className={({ isActive }) =>
                `flex min-h-16 flex-col items-center justify-center gap-1 font-semibold ${
                  isActive ? activeText[role] : "text-muted"
                }`
              }
            >
              {({ isActive }) => (
                <>
                  <span
                    className={`flex h-8 w-14 items-center justify-center rounded-full ${isActive ? activePill[role] : ""}`}
                  >
                    <Icon className="size-6" />
                  </span>
                  <span className="text-sm leading-none">{label}</span>
                </>
              )}
            </NavLink>
          </li>
        ))}
      </ul>
    </nav>
  );
}
