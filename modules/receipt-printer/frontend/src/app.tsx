import { useState } from 'react'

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

export function ModuleApp() {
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

  return (
    <ModuleLayout>
      <ReceiptPrinter receipt={receipt} onPrint={printReceipt} />
    </ModuleLayout>
  )
}
