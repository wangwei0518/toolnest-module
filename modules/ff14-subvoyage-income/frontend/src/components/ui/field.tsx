import { useMemo } from "react"
import { cva, type VariantProps } from "class-variance-authority"
import { cn } from "@/lib/utils"

import { Label } from "@/components/ui/label"
import { Separator } from "@/components/ui/separator"

function FieldSet({ className, ...props }: React.ComponentProps<"fieldset">) {
  return (
    <fieldset
      data-slot="field-set"
      className={cn(
        "subv:flex subv:flex-col subv:gap-4 subv:has-[>[data-slot=checkbox-group]]:gap-3 subv:has-[>[data-slot=radio-group]]:gap-3",
        className
      )}
      {...props}
    />
  )
}

function FieldLegend({
  className,
  variant = "legend",
  ...props
}: React.ComponentProps<"legend"> & { variant?: "legend" | "label" }) {
  return (
    <legend
      data-slot="field-legend"
      data-variant={variant}
      className={cn(
        "subv:mb-2 subv:font-medium subv:data-[variant=label]:text-xs/relaxed subv:data-[variant=legend]:text-sm",
        className
      )}
      {...props}
    />
  )
}

function FieldGroup({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="field-group"
      className={cn(
        "subv:group/field-group subv:@container/field-group subv:flex subv:w-full subv:flex-col subv:gap-4 subv:data-[slot=checkbox-group]:gap-3 subv:*:data-[slot=field-group]:gap-4",
        className
      )}
      {...props}
    />
  )
}

const fieldVariants = cva(
  "subv:group/field subv:flex subv:w-full subv:gap-2 subv:data-[invalid=true]:text-destructive",
  {
    variants: {
      orientation: {
        vertical: "subv:flex-col subv:*:w-full subv:[&>.sr-only]:w-auto",
        horizontal:
          "subv:flex-row subv:items-center subv:has-[>[data-slot=field-content]]:items-start subv:*:data-[slot=field-label]:flex-auto subv:has-[>[data-slot=field-content]]:[&>[role=checkbox],[role=radio]]:mt-px",
        responsive:
          "subv:flex-col subv:*:w-full subv:@md/field-group:flex-row subv:@md/field-group:items-center subv:@md/field-group:*:w-auto subv:@md/field-group:has-[>[data-slot=field-content]]:items-start subv:@md/field-group:*:data-[slot=field-label]:flex-auto subv:[&>.sr-only]:w-auto subv:@md/field-group:has-[>[data-slot=field-content]]:[&>[role=checkbox],[role=radio]]:mt-px",
      },
    },
    defaultVariants: {
      orientation: "vertical",
    },
  }
)

function Field({
  className,
  orientation = "vertical",
  ...props
}: React.ComponentProps<"div"> & VariantProps<typeof fieldVariants>) {
  return (
    <div
      role="group"
      data-slot="field"
      data-orientation={orientation}
      className={cn(fieldVariants({ orientation }), className)}
      {...props}
    />
  )
}

function FieldContent({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="field-content"
      className={cn(
        "subv:group/field-content subv:flex subv:flex-1 subv:flex-col subv:gap-0.5 subv:leading-snug",
        className
      )}
      {...props}
    />
  )
}

function FieldLabel({
  className,
  ...props
}: React.ComponentProps<typeof Label>) {
  return (
    <Label
      data-slot="field-label"
      className={cn(
        "subv:group/field-label subv:peer/field-label subv:flex subv:w-fit subv:gap-2 subv:leading-snug subv:group-data-[disabled=true]/field:opacity-50 subv:has-data-checked:bg-primary/5 subv:has-[>[data-slot=field]]:rounded-md subv:has-[>[data-slot=field]]:border subv:has-[>[data-slot=field]]:not-has-[:disabled,[data-disabled]]:hover:bg-input/40 subv:has-[>[data-slot=field]]:has-[:focus-visible]:border-ring subv:has-[>[data-slot=field]]:has-[:focus-visible]:ring-2 subv:has-[>[data-slot=field]]:has-[:focus-visible]:ring-ring/30 subv:*:data-[slot=field]:p-2 subv:dark:has-data-checked:bg-primary/10",
        "subv:has-[>[data-slot=field]]:w-full subv:has-[>[data-slot=field]]:flex-col",
        className
      )}
      {...props}
    />
  )
}

function FieldTitle({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="field-label"
      className={cn(
        "subv:flex subv:w-fit subv:items-center subv:gap-2 subv:text-xs/relaxed subv:font-medium subv:group-data-[disabled=true]/field:opacity-50",
        className
      )}
      {...props}
    />
  )
}

function FieldDescription({ className, ...props }: React.ComponentProps<"p">) {
  return (
    <p
      data-slot="field-description"
      className={cn(
        "subv:text-left subv:text-xs/relaxed subv:leading-normal subv:font-normal subv:text-muted-foreground subv:group-has-data-horizontal/field:text-balance subv:[[data-variant=legend]+&]:-mt-1.5",
        "subv:last:mt-0 subv:nth-last-2:-mt-1",
        "subv:[&>a]:underline subv:[&>a]:underline-offset-4 subv:[&>a:hover]:text-primary",
        className
      )}
      {...props}
    />
  )
}

function FieldSeparator({
  children,
  className,
  ...props
}: React.ComponentProps<"div"> & {
  children?: React.ReactNode
}) {
  return (
    <div
      data-slot="field-separator"
      data-content={!!children}
      className={cn(
        "subv:relative subv:-my-2 subv:h-5 subv:text-xs/relaxed subv:group-data-[variant=outline]/field-group:-mb-2",
        className
      )}
      {...props}
    >
      <Separator className="subv:absolute subv:inset-0 subv:top-1/2" />
      {children && (
        <span
          className="subv:relative subv:mx-auto subv:block subv:w-fit subv:bg-background subv:px-2 subv:text-muted-foreground"
          data-slot="field-separator-content"
        >
          {children}
        </span>
      )}
    </div>
  )
}

function FieldError({
  className,
  children,
  errors,
  ...props
}: React.ComponentProps<"div"> & {
  errors?: Array<{ message?: string } | undefined>
}) {
  const content = useMemo(() => {
    if (children) {
      return children
    }

    if (!errors?.length) {
      return null
    }

    const uniqueErrors = [
      ...new Map(errors.map((error) => [error?.message, error])).values(),
    ]

    if (uniqueErrors?.length == 1) {
      return uniqueErrors[0]?.message
    }

    return (
      <ul className="subv:ml-4 subv:flex subv:list-disc subv:flex-col subv:gap-1">
        {uniqueErrors.map(
          (error, index) =>
            error?.message && <li key={index}>{error.message}</li>
        )}
      </ul>
    )
  }, [children, errors])

  if (!content) {
    return null
  }

  return (
    <div
      role="alert"
      data-slot="field-error"
      className={cn("subv:text-xs/relaxed subv:font-normal subv:text-destructive", className)}
      {...props}
    >
      {content}
    </div>
  )
}

export {
  Field,
  FieldLabel,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLegend,
  FieldSeparator,
  FieldSet,
  FieldContent,
  FieldTitle,
}
