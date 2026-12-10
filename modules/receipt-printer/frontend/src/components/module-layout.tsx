import type { ReactNode } from "react";

export function ModuleLayout({ children }: { children: ReactNode }) {
  return (
    <section className="tn-receipt-printer mx-auto w-full max-w-5xl">
      <div className="receipt-stage grid justify-items-center gap-6 rounded-xl border px-3 py-6 sm:gap-8 sm:px-8 sm:py-8">
        <header className="grid gap-2 text-center">
          <h1 className="text-2xl font-semibold">小票打印机</h1>
          <p className="text-sm text-muted-foreground">点击打印，出纸后向下拖动小票</p>
        </header>
        {children}
      </div>
    </section>
  );
}
