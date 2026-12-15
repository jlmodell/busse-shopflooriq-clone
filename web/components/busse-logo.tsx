import Image from "next/image";

export function BusseLogo({
  className = "busse-logo",
  width = 150,
  height = 44,
}: {
  className?: string;
  width?: number;
  height?: number;
}) {
  return (
    <Image
      className={className}
      src="/busse-logo.png"
      width={width}
      height={height}
      alt="busse Hospital Disposables"
      priority
    />
  );
}
