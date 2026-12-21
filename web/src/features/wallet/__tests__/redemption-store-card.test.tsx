import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'

import { RedemptionStoreCard } from '../components/redemption-store-card'

describe('wallet redemption store', () => {
  it('offers the approved shop and order links in isolated new tabs', () => {
    const template = document.createElement('template')
    template.innerHTML = renderToStaticMarkup(<RedemptionStoreCard />)
    const links = [...template.content.querySelectorAll('a')]
    expect(template.content.querySelector('h2')?.textContent).toBe('云猫兑换码商铺')
    expect(template.content.textContent).toContain('购买 → 返回查看兑换码 → 回钱包兑换')
    expect(links.map((a) => a.textContent?.trim())).toEqual(['打开店铺', '订单查询'])
    expect(links.map((a) => a.getAttribute('href'))).toEqual([
      'https://catfk.com/shop/baiyangzz',
      'https://catfk.com/order',
    ])
    for (const link of links) {
      expect(link.target).toBe('_blank')
      expect(link.relList.contains('noopener')).toBe(true)
      expect(link.relList.contains('noreferrer')).toBe(true)
    }
  })

  it('appears between the wallet overview and existing recharge controls', () => {
    const source = readFileSync(resolve(dirname(fileURLToPath(import.meta.url)), '../index.tsx'), 'utf8')
    const stats = source.indexOf('<WalletStatsCard ')
    const store = source.indexOf('<RedemptionStoreCard />')
    const recharge = source.indexOf('<RechargeFormCard')
    expect(stats).toBeGreaterThan(-1)
    expect(store).toBeGreaterThan(stats)
    expect(recharge).toBeGreaterThan(store)
  })
})
