"use client";

import { useEffect } from "react";
import { loadPlantSettings } from "@/lib/settings/settings";

/** Loads the plant time zone once so every clock and time uses it. */
export function PlantTimeZone() {
  useEffect(() => {
    void loadPlantSettings().catch(() => undefined); // signed out: PC zone until sign-in
  }, []);
  return null;
}
