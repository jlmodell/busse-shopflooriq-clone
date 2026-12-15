import Link from "next/link";
import { ADMIN_LINKS } from "@/lib/admin/links";

export default function AdminHome() {
  return (
    <div className="flex flex-col gap-4">
      <h1 className="text-2xl font-medium">Admin</h1>
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {ADMIN_LINKS.filter((l) => l.href !== "/admin").map((l) => (
          <Link
            key={l.href}
            href={l.href}
            className="rounded-lg border p-4 hover:bg-muted/50"
          >
            <p className="font-medium">{l.label}</p>
            <p className="text-sm text-muted-foreground">{l.blurb}</p>
          </Link>
        ))}
      </div>
    </div>
  );
}
