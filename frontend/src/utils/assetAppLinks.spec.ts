import { describe, expect, it } from 'vitest'
import type { AssetApplicationLink, CatalogBookmarkRecord } from '../types/api'
import {
  assetLinkLookupKey,
  indexAppLinksByAsset,
  indexDbAppNames,
  mergeAppAndShortLabels,
} from './assetAppLinks'
import { dbOptionText } from './dbPickerMarks'

describe('assetAppLinks and dbPickerMarks unification', () => {
  const sampleLinks: AssetApplicationLink[] = [
    {
      application_id: 'app-1',
      application_name: 'Portal Facturación',
      criticality: 'critical',
      asset_kind: 'database',
      asset_key: 'srv-1/CoreERP',
      usage_role: 'owner',
      database_id: 'db-1',
    },
    {
      application_id: 'app-2',
      application_name: 'ERP Contable',
      criticality: 'high',
      asset_kind: 'database',
      asset_key: 'srv-1/CoreERP',
      usage_role: 'read',
      database_id: 'db-1',
    },
  ]

  it('indexes links by canonical asset key and by database id without duplicates', () => {
    const byAsset = indexAppLinksByAsset([...sampleLinks, sampleLinks[0]!])
    expect(byAsset.get(assetLinkLookupKey('database', 'SRV-1/coreerp'))).toHaveLength(2)

    const byDb = indexDbAppNames([...sampleLinks, sampleLinks[0]!])
    expect(byDb.get('db-1')).toEqual(['Portal Facturación', 'ERP Contable'])
  })

  it('deduplicates short bookmark app: label when it matches a formal linked application', () => {
    expect(mergeAppAndShortLabels(['Portal Facturación'], 'portal facturación')).toEqual({
      appNames: ['Portal Facturación'],
      extraShortLabel: '',
    })
    expect(mergeAppAndShortLabels(['Portal Facturación'], 'LEGACY')).toEqual({
      appNames: ['Portal Facturación'],
      extraShortLabel: 'LEGACY',
    })
  })

  it('renders formal application names in dbOptionText and merges distinct short labels', () => {
    const bm: CatalogBookmarkRecord = {
      id: 'bm-1',
      target_kind: 'database',
      target_id: 'db-1',
      server_id: 'srv-1',
      database_id: 'db-1',
      label: 'CoreERP',
      group_name: '',
      tags: ['app:Portal Facturación', 'marker:critical'],
      is_favorite: true,
      recommended_account: '',
      notes: '',
      created_at: '',
      updated_at: '',
    }
    // Matching app: tag is not duplicated
    const text = dbOptionText('CoreERP', bm, ['Portal Facturación', 'ERP Contable'])
    expect(text).toContain('★ CoreERP (Portal Facturación, ERP Contable)')
    expect(text).not.toContain('Portal Facturación, ERP Contable, Portal Facturación')

    // Distinct short label is kept alongside formal app
    const bmExtra = { ...bm, tags: ['app:v2'] }
    expect(dbOptionText('CoreERP', bmExtra, ['Portal Facturación'])).toBe('★ CoreERP (Portal Facturación, v2)')

    // Works with no bookmark at all when linked to a formal app
    expect(dbOptionText('CoreERP', undefined, ['Portal Facturación'])).toBe('CoreERP (Portal Facturación)')
  })
})
