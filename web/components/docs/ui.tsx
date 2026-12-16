import type { ReactNode } from "react";
import type { DocStatus } from "@/lib/docs/docs";
import { STATUS_LABEL } from "@/lib/docs/docs";

export const maroon = {
  btn: "rounded-md bg-[#7A1F2B] px-4 py-2 font-medium text-white hover:bg-[#5C1620] disabled:opacity-50",
  ghost:
    "rounded-md border border-[#E6C9CE] px-3 py-1.5 text-sm text-[#7A1F2B] hover:bg-[#F7ECEE] dark:text-[#f0b9c2]",
  card: "rounded-xl border border-[#E6C9CE] bg-white p-4 dark:border-[#4a2a30] dark:bg-[#26161a]",
  field:
    "rounded-md border border-[#E6C9CE] bg-white px-2 py-1.5 text-sm dark:border-[#4a2a30] dark:bg-[#1c1012]",
};

const PILL: Record<DocStatus, string> = {
  in_review: "bg-amber-100 text-amber-900",
  changes_requested: "bg-sky-100 text-sky-900",
  approved: "bg-green-100 text-green-900",
  rejected: "bg-red-100 text-red-900",
  withdrawn: "bg-gray-200 text-gray-700",
};

export function StatusPill({ status }: { status: DocStatus }) {
  return (
    <span
      className={`rounded-full px-2 py-0.5 text-xs font-semibold ${PILL[status]}`}
    >
      {STATUS_LABEL[status]}
    </span>
  );
}

export function Card({
  children,
  className = "",
}: {
  children: ReactNode;
  className?: string;
}) {
  return <div className={`${maroon.card} ${className}`}>{children}</div>;
}

export function OverdueBadge() {
  return (
    <span className="rounded-full bg-red-600 px-2 py-0.5 text-xs font-semibold text-white">
      Overdue
    </span>
  );
}
