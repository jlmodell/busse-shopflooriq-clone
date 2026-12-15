"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { ADMIN_LINKS } from "@/lib/admin/links";

export function AdminNav() {
  const path = usePathname();
  return (
    <nav
      aria-label="Admin"
      className="flex gap-1 overflow-x-auto md:flex-col md:overflow-visible"
    >
      {ADMIN_LINKS.map((l) => {
        const on =
          l.href === "/admin" ? path === "/admin" : path.startsWith(l.href);
        return (
          <Link
            key={l.href}
            href={l.href}
            aria-current={on ? "page" : undefined}
            className={`whitespace-nowrap rounded-md px-3 py-2 text-sm ${on ? "bg-muted font-semibold" : "hover:bg-muted/60"}`}
          >
            {l.label}
          </Link>
        );
      })}
    </nav>
  );
}
