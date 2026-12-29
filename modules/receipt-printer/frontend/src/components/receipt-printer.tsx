import { RiArrowLeftSLine, RiArrowRightSLine } from '@remixicon/react'
import { memo, useEffect, useLayoutEffect, useMemo, useRef, useState, type AnimationEvent, type CSSProperties, type PointerEvent } from 'react'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { barcode, formatAmount, type Receipt } from '../receipt-data'

type Phase = 'ready' | 'printing' | 'tearing' | 'empty'

interface PinnedReceipt {
  id: number
  receipt: Receipt
}

type SlideDirection = 'left' | 'right'

interface StackDrag {
  id: number
  x: number
  y: number
  axis: 'x' | 'y' | null
  card: HTMLDivElement
  width: number
  offset: number
  previewId: number | null
}

const phaseLabels: Record<Phase, string> = {
  ready: '可以撕下',
  printing: '正在出纸',
  tearing: '正在固定',
  empty: '已钉住',
}

const tearDistance = 64
const swipeDistance = 48
const visibleStackSize = 4
export const ReceiptPaper = memo(function ReceiptPaper({ receipt, copyNumber }: { receipt: Receipt; copyNumber?: number }) {
  const total = receipt.items.reduce((sum, item) => sum + item.quantity * item.unitPrice, 0)

  return (
    <section className="receipt-paper grid gap-3 px-5 py-5 sm:px-6" aria-label="小票明细">
      <div className="grid justify-items-center gap-0.5">
        <h2 className="text-2xl font-bold tracking-wide [overflow-wrap:anywhere]">{receipt.shop}</h2>
        <div className="flex flex-wrap justify-center gap-2 text-xs">
          <time dateTime={receipt.date}>{receipt.date}</time>
          {copyNumber !== undefined && <span>#{copyNumber}</span>}
        </div>
      </div>
      <ul className="receipt-items grid gap-1.5 border-y border-dashed py-3 text-sm" aria-label="商品">
        {receipt.items.map(({ name, quantity, unitPrice }, index) => (
          <li className="grid grid-cols-[minmax(0,1fr)_auto_auto] items-baseline gap-3 text-left" key={index}>
            <span className="[overflow-wrap:anywhere]">{name}</span>
            <span>×{quantity}</span>
            <span className="min-w-[5ch] text-right tabular-nums">{formatAmount(quantity * unitPrice)}</span>
          </li>
        ))}
      </ul>
      <div className="receipt-total flex flex-wrap items-baseline justify-between gap-1 border-b border-dashed pb-3 font-semibold">
        <span>合计</span>
        <span className="text-xl tabular-nums">{formatAmount(total)}</span>
      </div>
      <div className="grid justify-items-center gap-1">
        <div className="receipt-barcode flex h-7 max-w-full" aria-hidden="true">
          {Array.from(barcode, (width, index) => (
            <span className={index % 2 === 0 ? 'bg-current' : undefined} key={index} style={{ flexGrow: Number(width) }} />
          ))}
        </div>
        <span className="font-mono text-xs tracking-widest [overflow-wrap:anywhere]">{receipt.reference}</span>
      </div>
    </section>
  )
})

export function ReceiptPrinter({ receipt, onPrint, onExport, exporting }: {
  receipt: Receipt
  onPrint: () => void
  onExport: (receipt: Receipt, copyNumber?: number) => void
  exporting: boolean
}) {
  const [phase, setPhase] = useState<Phase>('ready')
  const [dragging, setDragging] = useState(false)
  const [pinnedReceipts, setPinnedReceipts] = useState<PinnedReceipt[]>([])
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [removingId, setRemovingId] = useState<number | null>(null)
  const [turningPage, setTurningPage] = useState<{ page: PinnedReceipt; direction: SlideDirection; fromX: number } | null>(null)
  const [swipePreviewId, setSwipePreviewId] = useState<number | null>(null)
  const nextReceiptId = useRef(1)
  const drag = useRef<{ id: number; startY: number } | null>(null)
  const stackDrag = useRef<StackDrag | null>(null)
  const stackFrame = useRef<number | null>(null)
  const skipBrowseClick = useRef(false)
  const paper = useRef<HTMLDivElement>(null)
  const pinnedPaper = useRef<HTMLDivElement>(null)
  const release = useRef<{ x: number; y: number; angle: string } | null>(null)
  const canTear = phase === 'ready'
  const stackBusy = phase === 'tearing' || removingId !== null || turningPage !== null
  const busy = phase === 'printing' || stackBusy
  const receiptHistory = useMemo(() => [...pinnedReceipts].sort((a, b) => a.id - b.id), [pinnedReceipts])
  const selectedIndex = receiptHistory.findIndex(({ id }) => id === selectedId)
  const selected = receiptHistory[selectedIndex]
  const swipePreview = pinnedReceipts.find(({ id }) => id === swipePreviewId && id !== selectedId)
  const backgroundReceipts = pinnedReceipts
    .filter(({ id }) => id !== selectedId && id !== turningPage?.page.id)
    .slice(1 - visibleStackSize)
  const visibleStack = selected ? [...backgroundReceipts, selected] : []
  const stackDepths = new Map(visibleStack.map(({ id }, index) => [id, visibleStack.length - index - 1]))
  // Keep both swipe targets mounted so revealing one can animate from its resting position.
  const mountedIds = new Set([
    ...pinnedReceipts.slice(-visibleStackSize - 1).map(({ id }) => id),
    adjacentReceipt('left')?.id,
    adjacentReceipt('right')?.id,
    turningPage?.page.id,
  ])
  const tallest = receiptHistory.reduce<PinnedReceipt | undefined>((longest, entry) => (
    !longest || entry.receipt.items.length > longest.receipt.items.length ? entry : longest
  ), undefined)

  useEffect(() => () => {
    if (stackFrame.current !== null) cancelAnimationFrame(stackFrame.current)
  }, [])

  useLayoutEffect(() => {
    if (phase !== 'tearing' || !release.current || !pinnedPaper.current) return
    const destination = pinnedPaper.current.parentElement!.getBoundingClientRect()
    const { x, y, angle } = release.current
    const { style } = pinnedPaper.current
    style.setProperty('--release-x', `${x - destination.left}px`)
    style.setProperty('--release-y', `${y - destination.top}px`)
    style.setProperty('--release-angle', angle)
  }, [phase])

  function resetPull() {
    paper.current?.style.removeProperty('--pull')
    paper.current?.style.removeProperty('--pull-angle')
  }

  function finishAnimation(event: AnimationEvent<HTMLDivElement>) {
    if (phase === 'printing' && event.target === event.currentTarget && event.animationName === 'tn-receipt-settle') {
      setPhase('ready')
    }
  }

  function print() {
    if (busy || drag.current || stackDrag.current) return
    onPrint()
    setPhase(window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'ready' : 'printing')
  }

  function tear() {
    if (!canTear || stackBusy || drag.current || stackDrag.current || !paper.current) return
    // Measure from the slot before hiding the attached paper and laying out the pinned copy.
    const slot = paper.current.parentElement!.getBoundingClientRect()
    const { style } = paper.current
    release.current = {
      x: slot.left,
      y: slot.top + (Number.parseFloat(style.getPropertyValue('--pull')) || 0),
      angle: style.getPropertyValue('--pull-angle') || '0deg',
    }
    resetPull()
    setSwipePreviewId(null)
    const id = nextReceiptId.current++
    setPinnedReceipts((receipts) => [...receipts, { id, receipt }])
    setSelectedId(id)
    setPhase(window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'empty' : 'tearing')
  }

  function startDrag(event: PointerEvent<HTMLDivElement>) {
    if (!canTear || stackBusy || drag.current || stackDrag.current || !event.isPrimary || event.button !== 0) return
    drag.current = { id: event.pointerId, startY: event.clientY }
    event.currentTarget.setPointerCapture(event.pointerId)
    setDragging(true)
  }

  function moveDrag(event: PointerEvent<HTMLDivElement>) {
    if (drag.current?.id !== event.pointerId) return
    const distance = Math.max(0, event.clientY - drag.current.startY)
    const pull = Math.min(distance, tearDistance) * 0.38
    paper.current?.style.setProperty('--pull', `${pull}px`)
    paper.current?.style.setProperty('--pull-angle', `${pull / 14}deg`)
  }

  function finishDrag(event: PointerEvent<HTMLDivElement>) {
    if (drag.current?.id !== event.pointerId) return
    const shouldTear = event.type === 'pointerup' && event.clientY - drag.current.startY >= tearDistance
    drag.current = null
    setDragging(false)
    if (shouldTear) tear()
    else resetPull()
  }

  function adjacentReceipt(direction: SlideDirection) {
    if (receiptHistory.length < 2) return
    const step = direction === 'left' ? 1 : -1
    return receiptHistory[(selectedIndex + step + receiptHistory.length) % receiptHistory.length]
  }

  function swipeTarget(direction: SlideDirection) {
    // A left swipe reveals the sheet that is already directly beneath the top sheet.
    return direction === 'left' ? backgroundReceipts.at(-1) : adjacentReceipt(direction)
  }

  function showReceipt(direction: SlideDirection, fromX = 0, next = swipeTarget(direction)) {
    if (stackBusy || drag.current || stackDrag.current || !selected || !next || next.id === selected.id) return
    setSwipePreviewId(null)
    if (!window.matchMedia('(prefers-reduced-motion: reduce)').matches) setTurningPage({ page: selected, direction, fromX })
    setPinnedReceipts((stack) => [selected, ...stack.filter(({ id }) => id !== selected.id && id !== next.id), next])
    setSelectedId(next.id)
  }

  function finishRemoval() {
    const neighbor = receiptHistory[selectedIndex - 1] ?? receiptHistory[selectedIndex + 1]
    setPinnedReceipts((stack) => {
      const remaining = stack.filter(({ id }) => id !== selectedId && id !== neighbor?.id)
      return neighbor ? [...remaining, neighbor] : remaining
    })
    setSelectedId(neighbor?.id ?? null)
    setRemovingId(null)
  }

  function removeSelected() {
    if (stackBusy || drag.current || stackDrag.current || !selected) return
    setSwipePreviewId(null)
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) finishRemoval()
    else setRemovingId(selected.id)
  }

  function startStackDrag(event: PointerEvent<HTMLButtonElement>) {
    const card = pinnedPaper.current
    if (stackBusy || drag.current || stackDrag.current || !card || !event.isPrimary || event.button !== 0) return
    skipBrowseClick.current = false
    stackDrag.current = { id: event.pointerId, x: event.clientX, y: event.clientY, axis: null, card, width: card.offsetWidth, offset: 0, previewId: swipePreviewId }
    event.currentTarget.setPointerCapture(event.pointerId)
  }

  function moveStackDrag(event: PointerEvent<HTMLButtonElement>) {
    const gesture = stackDrag.current
    if (!gesture || gesture.id !== event.pointerId) return
    const deltaX = event.clientX - gesture.x
    const deltaY = event.clientY - gesture.y
    if (gesture.axis === null && Math.hypot(deltaX, deltaY) >= 8) {
      gesture.axis = Math.abs(deltaX) > Math.abs(deltaY) ? 'x' : 'y'
      gesture.card.dataset.dragging = gesture.axis
    }
    if (gesture.axis === null) return
    if (gesture.axis === 'x') {
      const direction = deltaX < 0 ? 'left' : 'right'
      const target = swipeTarget(direction)
      const previewId = direction === 'right' && target?.id !== backgroundReceipts.at(-1)?.id
        ? target?.id ?? null
        : null
      if (previewId !== gesture.previewId) {
        gesture.previewId = previewId
        setSwipePreviewId(previewId)
      }
      gesture.offset = target ? Math.max(-gesture.width, Math.min(gesture.width, deltaX)) : 28 * Math.tanh(deltaX / 100)
    } else {
      gesture.offset = Math.min(tearDistance, Math.max(0, deltaY)) * 0.45
    }

    if (stackFrame.current === null) {
      stackFrame.current = requestAnimationFrame(() => {
        stackFrame.current = null
        gesture.card.style.setProperty(gesture.axis === 'x' ? '--stack-swipe' : '--stack-pull', `${gesture.offset}px`)
      })
    }
  }

  function finishStackDrag(event: PointerEvent<HTMLButtonElement>) {
    const gesture = stackDrag.current
    if (!gesture || gesture.id !== event.pointerId) return
    stackDrag.current = null
    if (stackFrame.current !== null) {
      cancelAnimationFrame(stackFrame.current)
      stackFrame.current = null
    }
    const deltaX = event.clientX - gesture.x
    const deltaY = event.clientY - gesture.y
    const axis = gesture.axis ?? (Math.abs(deltaX) > Math.abs(deltaY) ? 'x' : 'y')
    const card = gesture.card
    skipBrowseClick.current = gesture.axis !== null || Math.hypot(deltaX, deltaY) >= 8
    delete card.dataset.dragging
    if (event.type === 'pointerup' && axis === 'y' && deltaY >= tearDistance) {
      removeSelected()
      return
    }
    card.style.removeProperty('--stack-pull')
    const fromX = Number.parseFloat(card.style.getPropertyValue('--stack-swipe')) || 0
    card.style.removeProperty('--stack-swipe')
    const direction = deltaX < 0 ? 'left' : 'right'
    if (event.type === 'pointerup' && axis === 'x' && Math.abs(deltaX) >= swipeDistance && swipeTarget(direction)) {
      showReceipt(direction, fromX)
    } else if (fromX === 0 || window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
      setSwipePreviewId(null)
    }
  }

  return (
    <div className="receipt-printer grid w-full justify-items-center gap-5" data-phase={phase}>
      <div className="receipt-machine relative grid w-full min-w-0 justify-items-center">
        <div className="receipt-housing relative flex w-full justify-end rounded-xl px-4 pt-3 pb-6">
          <p className="relative z-20 flex items-center gap-2 text-xs font-medium" role="status">
            <span className="receipt-indicator size-2 rounded-full" aria-hidden="true" />
            {phase === 'empty' && pinnedReceipts.length === 0 ? '等待打印' : phaseLabels[phase]}
          </p>
          <div className="receipt-slot absolute z-10 rounded-full" aria-hidden="true" />
        </div>
        <div className="receipt-output relative">
          <div
            className={cn('receipt-pull', canTear && 'receipt-grabbable')}
            data-dragging={dragging}
            ref={paper}
            aria-hidden={!canTear}
            onPointerDown={startDrag}
            onPointerMove={moveDrag}
            onPointerUp={finishDrag}
            onPointerCancel={finishDrag}
            onLostPointerCapture={finishDrag}
            onAnimationEnd={finishAnimation}
          >
            <ReceiptPaper receipt={receipt} />
          </div>
        </div>
      </div>
      <div className="receipt-controls flex flex-wrap justify-center gap-3">
        <Button className="h-10 min-w-28 px-4" onClick={print} disabled={busy || dragging}>打印小票</Button>
        <Button className="h-10 min-w-28 px-4" variant="outline" onClick={tear} disabled={!canTear || stackBusy || dragging}>撕下小票</Button>
        <Button className="h-10 px-4" variant="outline" onClick={() => onExport(receipt)} disabled={!canTear || stackBusy || dragging || exporting}>导出 PNG</Button>
      </div>
      <div className="receipt-pinboard" role={pinnedReceipts.length ? 'region' : undefined} aria-label={pinnedReceipts.length ? '已固定的小票' : undefined}>
        {selected && (
          <>
            <div className="receipt-stack relative grid" data-single={pinnedReceipts.length === 1}>
              {tallest && (
                <div className="receipt-stack-sizing invisible" aria-hidden="true">
                  <ReceiptPaper receipt={tallest.receipt} copyNumber={tallest.id} />
                </div>
              )}
              {receiptHistory.filter(({ id }) => mountedIds.has(id)).map(({ id, receipt: pinnedReceipt }) => {
                const isTurning = id === turningPage?.page.id
                const isPreview = id === swipePreview?.id
                const depth = stackDepths.get(id)
                const layer = isPreview ? 0 : isTurning ? Math.min(pinnedReceipts.length - 1, visibleStackSize - 1) : depth ?? visibleStackSize
                const order = id === selectedId ? visibleStackSize + 2 : isPreview ? visibleStackSize + 1 : Math.max(1, visibleStackSize - layer)
                const inFlight = id === selectedId && phase === 'tearing'
                const isRemoving = id === removingId
                return (
                  <div
                    className="receipt-pinned-card"
                    key={id}
                    ref={id === selectedId ? pinnedPaper : undefined}
                    data-in-flight={inFlight}
                    data-removing={isRemoving}
                    data-slide={isTurning ? turningPage?.direction : undefined}
                    data-slide-hidden={isTurning && pinnedReceipts.length > visibleStackSize ? true : undefined}
                    data-current={id === selectedId}
                    data-stack-visible={depth !== undefined || isPreview || isTurning}
                    aria-hidden={isTurning || depth !== (phase === 'tearing' || removingId !== null ? 1 : 0)}
                    style={{ '--stack-layer': layer, '--stack-order': order, '--slide-from': isTurning ? `${turningPage?.fromX ?? 0}px` : undefined } as CSSProperties}
                    onTransitionEnd={(event) => {
                      if (event.target === event.currentTarget && event.propertyName === 'translate' && !stackDrag.current) setSwipePreviewId(null)
                    }}
                    onAnimationEnd={(event) => {
                      if (event.target !== event.currentTarget) return
                      if (inFlight && event.animationName === 'tn-receipt-pin-transfer') setPhase('empty')
                      if (isRemoving && event.animationName === 'tn-receipt-unpin') finishRemoval()
                      if (isTurning && event.animationName === 'tn-receipt-send-to-back') setTurningPage(null)
                    }}
                  >
                    <ReceiptPaper receipt={pinnedReceipt} copyNumber={id} />
                  </div>
                )
              })}
              <span className="receipt-pin absolute" aria-hidden="true" />
              <button
                type="button"
                className="receipt-stack-target absolute inset-0 rounded-sm focus-visible:outline-2 focus-visible:outline-ring"
                aria-label={pinnedReceipts.length > 1 ? '翻看上一张小票' : '拖动或按回车撕落这张小票'}
                aria-disabled={stackBusy}
                onPointerDown={startStackDrag}
                onPointerMove={moveStackDrag}
                onPointerUp={finishStackDrag}
                onPointerCancel={finishStackDrag}
                onLostPointerCapture={finishStackDrag}
                onClick={(event) => {
                  if (event.detail && skipBrowseClick.current) return
                  if (pinnedReceipts.length > 1) showReceipt('right')
                  else if (event.detail === 0) removeSelected()
                }}
              />
            </div>
            <div className="receipt-stack-controls flex flex-wrap items-center justify-center gap-2" style={{ '--stack-depth': Math.min(pinnedReceipts.length, visibleStackSize) - 1 } as CSSProperties}>
              <Button size="icon" variant="ghost" aria-label="上一张" focusableWhenDisabled disabled={stackBusy || pinnedReceipts.length < 2} onClick={() => showReceipt('right', 0, adjacentReceipt('right'))}><RiArrowLeftSLine /></Button>
              <p className="text-xs text-muted-foreground tabular-nums" aria-live="polite">第 {selectedIndex + 1} / {pinnedReceipts.length} 张</p>
              <Button size="icon" variant="ghost" aria-label="下一张" focusableWhenDisabled disabled={stackBusy || pinnedReceipts.length < 2} onClick={() => showReceipt('left', 0, adjacentReceipt('left'))}><RiArrowRightSLine /></Button>
              <Button variant="outline" onClick={removeSelected} disabled={stackBusy}>撕落这张</Button>
              <Button variant="outline" onClick={() => onExport(selected.receipt, selected.id)} disabled={stackBusy || exporting}>导出这张 PNG</Button>
            </div>
          </>
        )}
      </div>
    </div>
  )
}
