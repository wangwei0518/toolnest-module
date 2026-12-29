import { useEffect, useState } from 'react'
import type { ToolNestModuleContext } from '@toolnest/react-module-sdk'
import { Button } from '@/components/ui/button'
import type { Receipt } from './receipt-data'

import { ModuleLayout } from './components/module-layout'
import { ReceiptPaper, ReceiptPrinter } from './components/receipt-printer'

const sampleReceipt = {
  shop: '转角咖啡',
  items: [
    { name: '美式咖啡（热）', quantity: 1, unitPrice: 1800 },
    { name: '拿铁（热）', quantity: 1, unitPrice: 2400 },
    { name: '香草拿铁（冰）', quantity: 1, unitPrice: 1600 },
  ],
}

const menu = [
  { name: '美式咖啡（热）', unitPrice: 1800 },
  { name: '拿铁（热）', unitPrice: 2400 },
  { name: '香草拿铁（冰）', unitPrice: 1600 },
  { name: '燕麦拿铁', unitPrice: 2800 },
  { name: '冷萃咖啡', unitPrice: 2600 },
  { name: '肉桂卷', unitPrice: 1200 },
  { name: '蓝莓司康', unitPrice: 1400 },
  { name: '黄油可颂', unitPrice: 1500 },
]

type AppContext = Pick<ToolNestModuleContext, 'apiClient' | 'notify'>

type Draft = {
  receipt: { shop: string; items: { name: string; quantity: number; unit_price_fen: number }[] }
  date: string
  total_fen: number
}

function DraftPreview({ id, apiClient }: Pick<AppContext, 'apiClient'> & { id: string }) {
  const [draft, setDraft] = useState<Receipt>()
  const [failed, setFailed] = useState(false)
  useEffect(() => {
    if (!/^[a-f0-9]{64}$/.test(id)) {
      setFailed(true)
      return
    }
    let active = true
    void apiClient.get<Draft>('/modules/receipt-printer/drafts/' + id).then(({ receipt, date, total_fen }) => {
      const items = receipt.items.map(item => ({ name: item.name, quantity: item.quantity, unitPrice: item.unit_price_fen }))
      if (items.reduce((sum, item) => sum + item.quantity * item.unitPrice, 0) !== total_fen) throw new Error('金额不一致')
      if (active) setDraft({ shop: receipt.shop, date, items, reference: '草稿 ' + id.slice(0, 12) })
    }).catch(() => { if (active) setFailed(true) })
    return () => { active = false }
  }, [apiClient, id])
  return (
    <ModuleLayout draft>
      {draft ? (
        <div className="receipt-printer w-full min-w-0">
          <div className="mx-auto w-full max-w-md">
            <ReceiptPaper receipt={draft} />
          </div>
        </div>
      ) : <p role="status">{failed ? '无法读取这份草稿，请核对登录账户和预览链接。' : '正在读取草稿…'}</p>}
    </ModuleLayout>
  )
}

export function ModuleApp(props: AppContext) {
  const id = new URLSearchParams(window.location.search).get('draft')
  return id === null ? <PrinterDemo {...props} /> : <DraftPreview key={id} id={id} apiClient={props.apiClient} />
}

function PrinterDemo({ apiClient, notify }: AppContext) {
  const [exporting, setExporting] = useState(false)
  const [testing, setTesting] = useState(false)
  const [testResult, setTestResult] = useState<{ message: string }>()
  const [receipt, setReceipt] = useState(() => {
    const date = new Date().toLocaleDateString('sv-SE')
    return { ...sampleReceipt, date, reference: `${date.replaceAll('-', '')}0000` }
  })

  function printReceipt() {
    const available = [...menu]
    const itemCount = 1 + Math.floor(Math.random() * available.length)
    const items = Array.from({ length: itemCount }, () => {
      const index = Math.floor(Math.random() * available.length)
      const item = available.splice(index, 1)[0]!
      return { ...item, quantity: 1 + Math.floor(Math.random() * 3) }
    })

    setReceipt((previous) => {
      const date = new Date().toLocaleDateString('sv-SE')
      const prefix = date.replaceAll('-', '')
      const sequence = date === previous.date ? Number(previous.reference.slice(prefix.length)) + 1 : 1
      return { ...previous, date, items, reference: `${prefix}${String(sequence).padStart(4, '0')}` }
    })
  }

  async function exportReceipt(receiptToExport: Receipt, copyNumber?: number) {
    setExporting(true)
    try {
      const { downloadReceiptPng } = await import('./receipt-png')
      await downloadReceiptPng(receiptToExport, copyNumber)
    } catch {
      notify({ type: 'error', content: '小票 PNG 生成失败，请重试。' })
    } finally {
      setExporting(false)
    }
  }

  async function testNotification() {
    setTesting(true)
    setTestResult(undefined)
    try {
      setTestResult(await apiClient.post<{ message: string }>('/modules/receipt-printer/notifications/test'))
    } catch {
      setTestResult({ message: '未收到测试结果，请检查平台通知中心的投递记录。' })
    } finally {
      setTesting(false)
    }
  }

  return (
    <ModuleLayout>
      <ReceiptPrinter receipt={receipt} onPrint={printReceipt} onExport={exportReceipt} exporting={exporting} />
      <div className="grid justify-items-center gap-2">
        <Button variant="outline" disabled={testing} onClick={() => void testNotification()}>
          {testing ? '正在测试…' : '发送 QQ Bot 文字测试'}
        </Button>
        <p role="status" className="text-center text-xs text-muted-foreground">
          {testResult?.message}
        </p>
      </div>
    </ModuleLayout>
  )
}
