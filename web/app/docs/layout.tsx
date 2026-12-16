import type { ReactNode } from "react";
import { DocsNav } from "@/components/docs/docs-nav";
import { SiteChrome } from "@/components/site-chrome";

/** Document routing has its own maroon look so nobody mistakes it for the floor screens. */
export default function DocsLayout({ children }: { children: ReactNode }) {
  return (
    <SiteChrome current="/docs">
      <div className="docs-theme min-h-full bg-[#FBF6F7] dark:bg-[#1c1012]">
        <div className="bg-[#7A1F2B] text-white">
          <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-4 px-4 py-3">
            <h1 className="mr-auto text-2xl font-semibold tracking-tight text-white">
              Documents
            </h1>
            <DocsNav />
          </div>
        </div>
        <div className="mx-auto max-w-6xl px-4 py-6">{children}</div>
      </div>
    </SiteChrome>
  );
}
