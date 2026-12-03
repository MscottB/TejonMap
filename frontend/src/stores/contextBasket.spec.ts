import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it } from 'vitest'
import { useContextBasketStore } from './contextBasket'

describe('useContextBasketStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  it('deduplicates added items, supports removal and clearing, and builds ExportRequest', () => {
    const basket = useContextBasketStore()

    basket.addServers(['srv-1', 'srv-1'], { 'srv-1': 'Prod SQL' })
    basket.addDatabases(['db-1'], { 'db-1': 'CoreERP' })
    basket.addObject('obj-1', 'dbo.Orders')
    basket.addRoutine('rt-1', 'dbo.usp_Sync')
    basket.addLinks(['lnk-1'], { 'lnk-1': 'ERP_LINK' })
    basket.addSavedQuery('sq-1', 'Active Orders')

    expect(basket.totalCount).toBe(6)
    expect(basket.labelFor('srv-1')).toBe('Prod SQL')

    const req = basket.toExportRequest()
    expect(req.server_ids).toEqual(['srv-1'])
    expect(req.saved_query_ids).toEqual(['sq-1'])
    expect(req.redact_hosts).toBe(true)

    basket.removeServer('srv-1')
    expect(basket.serverIds).toEqual([])
    expect(basket.totalCount).toBe(5)

    basket.clearBasket()
    expect(basket.totalCount).toBe(0)
  })
})
