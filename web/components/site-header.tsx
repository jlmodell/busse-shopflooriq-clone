import Link from "next/link";

const LINKS = [
  { href: "/", label: "Home" },
  { href: "/kiosk", label: "Kiosk" },
  { href: "/board", label: "Board" },
  { href: "/tv", label: "TV" },
  { href: "/admin", label: "Admin" },
] as const;

export function SiteHeader({ current }: { current: string }) {
  return (
    <header className="border-b">
      <div className="mx-auto flex w-full max-w-5xl flex-wrap items-center justify-between gap-3 px-4 py-3">
        <Link href="/" className="text-base font-medium">
          Shop Floor
        </Link>
        <nav className="flex flex-wrap gap-1">
          {LINKS.map((link) => {
            const active = link.href === current;
            return (
              <Link
                key={link.href}
                href={link.href}
                aria-current={active ? "page" : undefined}
                className={
                  active
                    ? "rounded-md bg-muted px-2.5 py-1.5 text-sm text-foreground"
                    : "rounded-md px-2.5 py-1.5 text-sm text-muted-foreground"
                }
              >
                {link.label}
              </Link>
            );
          })}
        </nav>
      </div>
    </header>
  );
}
