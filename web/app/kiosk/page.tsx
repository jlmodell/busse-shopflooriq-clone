import { Suspense } from "react";
import { KioskPicker } from "@/components/kiosk-picker/kiosk-picker";

export default function KioskPage() {
  return (
    <Suspense
      fallback={
        <p className="kiosk-shell px-6 py-8 text-4xl text-navy">Loading…</p>
      }
    >
      <KioskPicker />
    </Suspense>
  );
}
