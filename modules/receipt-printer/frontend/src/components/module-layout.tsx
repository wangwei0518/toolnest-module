import type { ReactNode } from "react";

export function ModuleLayout({ children, draft = false }: { children: ReactNode; draft?: boolean }) {
  return (
    <section className="tn-receipt-printer mx-auto w-full max-w-5xl">
      <div className="receipt-stage grid justify-items-center gap-6 rounded-xl border px-3 py-6 sm:gap-8 sm:px-8 sm:py-8">
        <p className="text-center text-sm text-muted-foreground">{draft ? '个人草稿预览 · 未导出、未打印' : '点击打印，出纸后向下拖动小票'}</p>
        {children}
      </div>
    </section>
  );
}
