"use client"

import { Separator as SeparatorPrimitive } from "@base-ui/react/separator"
import { cn } from "@/lib/utils"

function Separator({
  className,
  orientation = "horizontal",
  ...props
}: SeparatorPrimitive.Props) {
  return (
    <SeparatorPrimitive
      data-slot="separator"
      orientation={orientation}
      className={cn(
        "subv:shrink-0 subv:bg-border subv:data-horizontal:h-px subv:data-horizontal:w-full subv:data-vertical:w-px subv:data-vertical:self-stretch",
        className
      )}
      {...props}
    />
  )
}

export { Separator }
