import * as React from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "cn";
import { Slot } from "radix-ui";

const buttonVariants = cva(
  "group/button inline-flex shrink-0 items-center justify-center rounded-full border bg-clip-padding text-base font-semibold whitespace-nowrap transition-all outline-none select-none focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/70 active:not-aria-[haspopup]:translate-y-px disabled:pointer-events-none disabled:opacity-45 aria-invalid:border-destructive aria-invalid:ring-2 aria-invalid:ring-destructive/30 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4",
  {
    variants: {
      variant: {
        default:
          "border-teal-deep text-fill-ink bg-[linear-gradient(180deg,#3ec3d2_0%,#0aa3b8_55%,#14a9bd_100%)] shadow-[inset_0_1px_0_rgba(255,255,255,0.55),0_8px_16px_rgba(7,31,42,0.12)] hover:brightness-[1.03]",
        outline:
          "border-stroke text-navy bg-[linear-gradient(180deg,var(--card)_0%,var(--cream)_100%)] shadow-[inset_0_1px_0_rgba(255,255,255,0.85),0_6px_14px_rgba(7,31,42,0.08)] hover:bg-hover hover:text-ink",
        secondary:
          "border-stroke text-navy bg-[linear-gradient(180deg,var(--card)_0%,var(--cream)_100%)] hover:text-ink",
        ghost:
          "border-transparent bg-transparent text-teal-deep shadow-none hover:underline",
        destructive:
          "border-destructive text-destructive bg-[linear-gradient(180deg,var(--card)_0%,#fdeceb_100%)] shadow-none hover:brightness-100 dark:bg-[linear-gradient(180deg,#3a1a1a_0%,#2a1212_100%)] dark:text-[#ffb4b4]",
        link: "border-transparent text-teal-deep underline-offset-4 hover:underline",
      },
      size: {
        default:
          "h-11 min-h-11 gap-1.5 px-4 has-data-[icon=inline-end]:pr-3 has-data-[icon=inline-start]:pl-3",
        xs: "h-6 gap-1 rounded-[min(var(--radius-md),10px)] px-2 text-xs in-data-[slot=button-group]:rounded-lg has-data-[icon=inline-end]:pr-1.5 has-data-[icon=inline-start]:pl-1.5 [&_svg:not([class*='size-'])]:size-3",
        sm: "h-7 gap-1 rounded-[min(var(--radius-md),12px)] px-2.5 text-[0.8rem] in-data-[slot=button-group]:rounded-lg has-data-[icon=inline-end]:pr-1.5 has-data-[icon=inline-start]:pl-1.5 [&_svg:not([class*='size-'])]:size-3.5",
        lg: "h-9 gap-1.5 px-2.5 has-data-[icon=inline-end]:pr-2 has-data-[icon=inline-start]:pl-2",
        icon: "size-8",
        "icon-xs":
          "size-6 rounded-[min(var(--radius-md),10px)] in-data-[slot=button-group]:rounded-lg [&_svg:not([class*='size-'])]:size-3",
        "icon-sm":
          "size-7 rounded-[min(var(--radius-md),12px)] in-data-[slot=button-group]:rounded-lg",
        "icon-lg": "size-9",
      },
    },
    defaultVariants: {
      variant: "default",
      size: "default",
    },
  },
);

function Button({
  className,
  variant = "default",
  size = "default",
  asChild = false,
  ...props
}: React.ComponentProps<"button"> &
  VariantProps<typeof buttonVariants> & {
    asChild?: boolean;
  }) {
  const Comp = asChild ? Slot.Root : "button";

  return (
    <Comp
      data-slot="button"
      data-variant={variant}
      data-size={size}
      className={cn(buttonVariants({ variant, size, className }))}
      {...props}
    />
  );
}

export { Button, buttonVariants };
