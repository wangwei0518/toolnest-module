import { Switch as SwitchPrimitive } from "@base-ui/react/switch"
import { cn } from "@/lib/utils"

function Switch({
  className,
  size = "default",
  ...props
}: SwitchPrimitive.Root.Props & {
  size?: "sm" | "default"
}) {
  return (
    <SwitchPrimitive.Root
      data-slot="switch"
      data-size={size}
      className={cn(
        "subv:peer subv:group/switch subv:relative subv:inline-flex subv:shrink-0 subv:items-center subv:rounded-full subv:border subv:border-transparent subv:transition-all subv:outline-none subv:group-has-[:focus-visible]/field-label:border-transparent subv:group-has-[:focus-visible]/field-label:ring-0 subv:after:absolute subv:after:-inset-x-3 subv:after:-inset-y-2 subv:focus-visible:border-ring subv:focus-visible:ring-2 subv:focus-visible:ring-ring/30 subv:aria-invalid:border-destructive subv:aria-invalid:ring-2 subv:aria-invalid:ring-destructive/20 subv:data-[size=default]:h-[16.6px] subv:data-[size=default]:w-[28px] subv:data-[size=sm]:h-[14px] subv:data-[size=sm]:w-[24px] subv:dark:aria-invalid:border-destructive/50 subv:dark:aria-invalid:ring-destructive/40 subv:data-checked:bg-primary subv:data-unchecked:bg-input subv:dark:data-unchecked:bg-input/80 subv:data-disabled:cursor-not-allowed subv:data-disabled:opacity-50",
        className
      )}
      {...props}
    >
      <SwitchPrimitive.Thumb
        data-slot="switch-thumb"
        className="subv:pointer-events-none subv:block subv:rounded-full subv:bg-background subv:ring-0 subv:transition-transform subv:group-data-[size=default]/switch:size-3.5 subv:group-data-[size=sm]/switch:size-3 subv:group-data-[size=default]/switch:data-checked:translate-x-[calc(100%-2px)] subv:group-data-[size=sm]/switch:data-checked:translate-x-[calc(100%-2px)] subv:dark:data-checked:bg-primary-foreground subv:group-data-[size=default]/switch:data-unchecked:translate-x-0 subv:group-data-[size=sm]/switch:data-unchecked:translate-x-0 subv:dark:data-unchecked:bg-foreground"
      />
    </SwitchPrimitive.Root>
  )
}

export { Switch }
