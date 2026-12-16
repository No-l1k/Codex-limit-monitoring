import type { ComponentProps } from "react";
import { Slot } from "@radix-ui/react-slot";
export function Button({
  asChild = false,
  className = "",
  ...props
}: ComponentProps<"button"> & { asChild?: boolean }) {
  const Comp = asChild ? Slot : "button";
  return (
    <Comp
      className={
        "inline-flex items-center justify-center gap-2 rounded-lg px-3 py-2 text-sm transition-colors disabled:opacity-40 " +
        className
      }
      {...props}
    />
  );
}
