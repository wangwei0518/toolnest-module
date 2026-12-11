import { barcode, formatAmount, type Receipt } from './receipt-data'

export async function downloadReceiptPng(receipt: Receipt, copyNumber?: number) {
  await document.fonts.ready

  const width = 360
  const height = 201 + receipt.items.length * 26
  const padding = 25
  const scale = 2
  const canvas = document.createElement('canvas')
  canvas.width = width * scale
  canvas.height = height * scale
  const ctx = canvas.getContext('2d')
  if (!ctx) throw new Error('Canvas unavailable')

  ctx.scale(scale, scale)
  ctx.fillStyle = '#fcf9ef'
  ctx.beginPath()
  ctx.moveTo(0, 0)
  ctx.lineTo(width, 0)
  ctx.lineTo(width, height - 5)
  for (let x = width; x > 0; x -= 10) {
    ctx.lineTo(x - 5, height)
    ctx.lineTo(x - 10, height - 5)
  }
  ctx.closePath()
  ctx.fill()

  ctx.fillStyle = '#18181b'
  ctx.textBaseline = 'alphabetic'
  ctx.textAlign = 'center'
  ctx.font = 'bold 25px system-ui, sans-serif'
  ctx.fillText(receipt.shop, width / 2, 46, width - 2 * padding)
  ctx.font = '13px system-ui, sans-serif'
  ctx.fillText(copyNumber === undefined ? receipt.date : `${receipt.date}  #${copyNumber}`, width / 2, 68)

  const rule = (y: number) => {
    ctx.strokeStyle = '#71717a'
    ctx.setLineDash([3, 3])
    ctx.beginPath()
    ctx.moveTo(padding, y)
    ctx.lineTo(width - padding, y)
    ctx.stroke()
  }

  rule(83)
  ctx.font = '15px system-ui, sans-serif'
  for (const [index, item] of receipt.items.entries()) {
    const y = 106 + index * 26
    ctx.textAlign = 'left'
    ctx.fillText(item.name, padding, y, width - 155)
    ctx.textAlign = 'right'
    ctx.fillText(`×${item.quantity}`, width - 108, y)
    ctx.fillText(formatAmount(item.unitPrice * item.quantity), width - padding, y)
  }

  const totalY = 112 + receipt.items.length * 26
  rule(totalY - 15)
  ctx.font = 'bold 18px system-ui, sans-serif'
  ctx.textAlign = 'left'
  ctx.fillText('合计', padding, totalY + 11)
  ctx.textAlign = 'right'
  ctx.fillText(formatAmount(receipt.items.reduce((sum, item) => sum + item.unitPrice * item.quantity, 0)), width - padding, totalY + 11)
  rule(totalY + 24)

  const bars = Array.from(barcode, Number)
  const barScale = 180 / bars.reduce((sum, size) => sum + size, 0)
  let barX = (width - 180) / 2
  for (const [index, size] of bars.entries()) {
    const barWidth = size * barScale
    if (index % 2 === 0) ctx.fillRect(barX, totalY + 36, barWidth, 28)
    barX += barWidth
  }
  ctx.textAlign = 'center'
  ctx.font = '12px monospace'
  ctx.fillText(receipt.reference, width / 2, totalY + 80)

  const png = await new Promise<Blob>((resolve, reject) => {
    canvas.toBlob((blob) => blob ? resolve(blob) : reject(new Error('PNG encoding failed')), 'image/png')
  })
  const url = URL.createObjectURL(png)
  const link = document.createElement('a')
  link.href = url
  link.download = `receipt-${receipt.reference}.png`
  link.click()
  window.setTimeout(() => URL.revokeObjectURL(url), 1000)
}
