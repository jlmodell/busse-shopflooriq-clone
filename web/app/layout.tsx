import type { Metadata } from "next";
import { Fraunces, Outfit } from "next/font/google";
import "./globals.css";
import { PlantTimeZone } from "@/components/plant-time-zone";

const outfit = Outfit({
  subsets: ["latin"],
  weight: ["400", "500", "600", "700"],
  variable: "--font-outfit",
  display: "swap",
  fallback: ["Arial", "sans-serif"],
  adjustFontFallback: true,
});

const fraunces = Fraunces({
  subsets: ["latin"],
  variable: "--font-fraunces",
  display: "swap",
  fallback: ["Times New Roman", "Georgia", "serif"],
  adjustFontFallback: true,
});

const themeBoot = `(function(){var t="light";try{var q=new URLSearchParams(location.search).get("theme");var s=localStorage.getItem("sfiq-theme");if(q==="light"||q==="dark"){t=q;localStorage.setItem("sfiq-theme",q);}else if(s==="light"||s==="dark")t=s;else if(window.matchMedia("(prefers-color-scheme: dark)").matches)t="dark";}catch(e){t="light";}document.documentElement.setAttribute("data-theme",t);document.documentElement.classList.toggle("dark",t==="dark");})();`;

export const metadata: Metadata = {
  title: "Shop Floor",
  description: "Busse shop floor tickets, queues, and andons.",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html
      lang="en"
      className={`${outfit.variable} ${fraunces.variable} h-full`}
      suppressHydrationWarning
    >
      <head>
        <script dangerouslySetInnerHTML={{ __html: themeBoot }} />
      </head>
      <body className="min-h-full">
        <PlantTimeZone />
        {children}
      </body>
    </html>
  );
}
