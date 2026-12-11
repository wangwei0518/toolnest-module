import { useState } from 'react'
import type { ToolNestModuleContext } from '@toolnest/react-module-sdk'
import { Button } from '@/components/ui/button'
import type { Receipt } from './receipt-data'

import { ModuleLayout } from './components/module-layout'
import { ReceiptPrinter } from './components/receipt-printer'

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

export function ModuleApp({ apiClient, notify }: AppContext) {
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
