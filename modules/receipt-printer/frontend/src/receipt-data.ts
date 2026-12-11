export interface Receipt {
  shop: string
  date: string
  reference: string
  items: readonly { name: string; quantity: number; unitPrice: number }[]
}

const money = new Intl.NumberFormat('zh-CN', { style: 'currency', currency: 'CNY' })
export const formatAmount = (cents: number) => money.format(cents / 100)
export const barcode = '2131132121122312312123112321123221211221121321212211212132111221'
