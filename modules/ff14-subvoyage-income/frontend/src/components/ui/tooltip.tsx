import { Tooltip as TooltipPrimitive } from "@base-ui/react/tooltip"
import { cn } from "@/lib/utils"

function TooltipProvider({
  delay = 0,
  ...props
}: TooltipPrimitive.Provider.Props) {
  return (
    <TooltipPrimitive.Provider
      data-slot="tooltip-provider"
      delay={delay}
      {...props}
    />
  )
}

function Tooltip({ ...props }: TooltipPrimitive.Root.Props) {
  return <TooltipPrimitive.Root data-slot="tooltip" {...props} />
}

function TooltipTrigger({ ...props }: TooltipPrimitive.Trigger.Props) {
  return <TooltipPrimitive.Trigger data-slot="tooltip-trigger" {...props} />
}

function TooltipContent({
  className,
  side = "top",
  sideOffset = 4,
  align = "center",
  alignOffset = 0,
  children,
  ...props
}: TooltipPrimitive.Popup.Props &
  Pick<
    TooltipPrimitive.Positioner.Props,
    "align" | "alignOffset" | "side" | "sideOffset"
  >) {
  return (
    <TooltipPrimitive.Portal>
      <TooltipPrimitive.Positioner
        align={align}
        alignOffset={alignOffset}
        side={side}
        sideOffset={sideOffset}
        className="subv:isolate subv:z-50"
      >
        <TooltipPrimitive.Popup
          data-slot="tooltip-content"
          className={cn(
            "subv:z-50 subv:inline-flex subv:w-fit subv:max-w-xs subv:origin-(--transform-origin) subv:items-center subv:gap-1.5 subv:rounded-md subv:bg-foreground subv:px-3 subv:py-1.5 subv:text-xs subv:text-background subv:has-data-[slot=kbd]:pr-1.5 subv:data-[side=bottom]:slide-in-from-top-2 subv:data-[side=inline-end]:slide-in-from-left-2 subv:data-[side=inline-start]:slide-in-from-right-2 subv:data-[side=left]:slide-in-from-right-2 subv:data-[side=right]:slide-in-from-left-2 subv:data-[side=top]:slide-in-from-bottom-2 subv:**:data-[slot=kbd]:relative subv:**:data-[slot=kbd]:isolate subv:**:data-[slot=kbd]:z-50 subv:**:data-[slot=kbd]:rounded-sm subv:data-[state=delayed-open]:animate-in subv:data-[state=delayed-open]:fade-in-0 subv:data-[state=delayed-open]:zoom-in-95 subv:data-open:animate-in subv:data-open:fade-in-0 subv:data-open:zoom-in-95 subv:data-closed:animate-out subv:data-closed:fade-out-0 subv:data-closed:zoom-out-95",
            className
          )}
          {...props}
        >
          {children}
          <TooltipPrimitive.Arrow className="subv:z-50 subv:size-2.5 subv:translate-y-[calc(-50%-2px)] subv:rotate-45 subv:rounded-[2px] subv:bg-foreground subv:fill-foreground subv:data-[side=bottom]:top-1 subv:data-[side=inline-end]:top-1/2 subv:data-[side=inline-end]:-left-1 subv:data-[side=inline-end]:-translate-y-1/2 subv:data-[side=inline-start]:top-1/2 subv:data-[side=inline-start]:-right-1 subv:data-[side=inline-start]:-translate-y-1/2 subv:data-[side=left]:top-1/2 subv:data-[side=left]:-right-1 subv:data-[side=left]:-translate-y-1/2 subv:data-[side=right]:top-1/2 subv:data-[side=right]:-left-1 subv:data-[side=right]:-translate-y-1/2 subv:data-[side=top]:-bottom-2.5" />
        </TooltipPrimitive.Popup>
      </TooltipPrimitive.Positioner>
    </TooltipPrimitive.Portal>
  )
}

export { Tooltip, TooltipTrigger, TooltipContent, TooltipProvider }
