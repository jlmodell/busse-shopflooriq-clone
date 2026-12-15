import { Suspense } from "react";
import { KioskScreen } from "@/components/kiosk/kiosk-screen";

export default function KioskPage() {
  return (
    <Suspense
      fallback={
        <p className="min-h-svh bg-black px-6 py-8 text-4xl font-bold text-white">
          Loading station…
        </p>
      }
    >
      <KioskScreen />
    </Suspense>
  );
}
