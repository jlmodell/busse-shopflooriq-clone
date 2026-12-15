"use client";

import { useEffect, useState } from "react";

export function ThemeToggle() {
  const [dark, setDark] = useState(false);

  useEffect(() => {
    setDark(document.documentElement.getAttribute("data-theme") === "dark");
  }, []);

  function toggle() {
    const next = dark ? "light" : "dark";
    document.documentElement.setAttribute("data-theme", next);
    document.documentElement.classList.toggle("dark", next === "dark");
    try {
      localStorage.setItem("sfiq-theme", next);
    } catch {
      // Private mode can reject the write. The attribute still switches.
    }
    setDark(next === "dark");
  }

  return (
    <button
      type="button"
      className="theme-toggle"
      aria-pressed={dark}
      aria-label="Switch color theme"
      onClick={toggle}
    >
      {dark ? "Light" : "Dark"}
    </button>
  );
}
