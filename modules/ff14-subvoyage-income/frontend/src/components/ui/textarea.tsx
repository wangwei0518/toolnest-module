import * as React from "react"
import { cn } from "@/lib/utils"

function Textarea({ className, ...props }: React.ComponentProps<"textarea">) {
  return (
    <textarea
      data-slot="textarea"
      className={cn(
        "subv:flex subv:field-sizing-content subv:min-h-16 subv:w-full subv:resize-none subv:rounded-md subv:border subv:border-input subv:bg-input/20 subv:px-2 subv:py-2 subv:text-sm subv:transition-colors subv:outline-none subv:placeholder:text-muted-foreground subv:focus-visible:border-ring subv:focus-visible:ring-2 subv:focus-visible:ring-ring/30 subv:disabled:cursor-not-allowed subv:disabled:opacity-50 subv:aria-invalid:border-destructive subv:aria-invalid:ring-2 subv:aria-invalid:ring-destructive/20 subv:md:text-xs/relaxed subv:dark:bg-input/30 subv:dark:aria-invalid:border-destructive/50 subv:dark:aria-invalid:ring-destructive/40",
        className
      )}
      {...props}
    />
  )
}

export { Textarea }
