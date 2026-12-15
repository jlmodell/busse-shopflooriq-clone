import { Suspense } from "react";
import { KioskScreen } from "@/components/kiosk/kiosk-screen";

export default async function StationKioskPage({
  params,
}: {
  params: Promise<{ stationId: string }>;
}) {
  const { stationId } = await params;
  return (
    <Suspense
      fallback={
        <p className="kiosk-shell px-6 py-8 text-4xl text-navy">
          Loading station…
        </p>
      }
    >
      <KioskScreen routeStationId={decodeURIComponent(stationId)} />
    </Suspense>
  );
}
