import Image from "next/image";
import Link from "next/link";

/**
 * The Busse logo. It links home ("/") by default on every screen; pass
 * href={null} when a parent already wraps it in a link. Kiosk screens pass
 * "/kiosk" so a station PC goes back to its own station.
 */
export function BusseLogo({
  className = "busse-logo",
  width = 150,
  height = 44,
  href = "/",
}: {
  className?: string;
  width?: number;
  height?: number;
  href?: string | null;
}) {
  const img = (
    <Image
      className={className}
      src="/busse-logo.png"
      width={width}
      height={height}
      alt="busse Hospital Disposables"
      priority
    />
  );
  if (href === null) return img;
  return (
    <Link href={href} aria-label="Home" className="inline-flex">
      {img}
    </Link>
  );
}
