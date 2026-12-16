"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

const LINKS = [
  { href: "/docs", label: "Inbox" },
  { href: "/docs/new", label: "+ Send a document" },
  { href: "/docs/routes", label: "Routes (admin)" },
];

export function DocsNav() {
  const path = usePathname();
  return (
    <nav aria-label="Documents" className="flex flex-wrap gap-1">
      {LINKS.map((l) => {
        const on =
          l.href === "/docs" ? path === "/docs" : path.startsWith(l.href);
        return (
          <Link
            key={l.href}
            href={l.href}
            aria-current={on ? "page" : undefined}
            className={`rounded-md px-3 py-1.5 text-sm font-medium ${on ? "bg-white text-[#7A1F2B]" : "text-white/90 hover:bg-white/15"}`}
          >
            {l.label}
          </Link>
        );
      })}
    </nav>
  );
}
