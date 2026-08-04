import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import { parseTiersFromExpr } from './billing-expr.ts'

describe('parseTiersFromExpr fixed request prices', () => {
  test('parses literal resolution tiers as per-request USD prices', () => {
    const tiers = parseTiersFromExpr(
      'tier("4k", 2.1) : tier("1080p", 0.75) : tier("720p", 0.65)'
    )

    assert.deepEqual(
      tiers.map(({ label, requestPrice }) => ({ label, requestPrice })),
      [
        { label: '4k', requestPrice: 2.1 },
        { label: '1080p', requestPrice: 0.75 },
        { label: '720p', requestPrice: 0.65 },
      ]
    )
  })

  test('parses a parameter-selected tier without changing token tiers', () => {
    const [requestTier] = parseTiersFromExpr('tier(param("resolution"), 0.2)')
    const [tokenTier] = parseTiersFromExpr('tier("default", p * 0.5 + c * 1.5)')

    assert.equal(requestTier.label, 'resolution')
    assert.equal(requestTier.requestPrice, 0.2)
    assert.equal(tokenTier.inputPrice, 0.5)
    assert.equal(tokenTier.outputPrice, 1.5)
    assert.equal(tokenTier.requestPrice, undefined)
  })
})
