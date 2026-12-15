import type { ReactNode } from "react";
import { AdminNav } from "@/components/admin/admin-nav";
import { SiteChrome } from "@/components/site-chrome";

export default function AdminLayout({ children }: { children: ReactNode }) {
  return (
    <SiteChrome current="/admin">
      <div className="mx-auto grid w-full max-w-7xl gap-6 px-4 py-6 md:grid-cols-[13rem_1fr]">
        <aside className="md:sticky md:top-4 md:self-start">
          <AdminNav />
        </aside>
        <div className="min-w-0">{children}</div>
      </div>
    </SiteChrome>
  );
}
