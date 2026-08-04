/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import type { PricingModel } from '../types'
import {
  getDynamicDisplayGroupRatio,
  getDynamicPricingSummary,
  hasDynamicRequestPrices,
} from './dynamic-price.ts'

function createModel(overrides: Partial<PricingModel> = {}): PricingModel {
  return {
    id: 1,
    model_name: 'grok-video-3-t',
    quota_type: 0,
    model_ratio: 37.5,
    completion_ratio: 1,
    enable_groups: ['Video-t'],
    billing_mode: 'tiered_expr',
    billing_expr: 'tier(param("resolution"), 0.2)',
    ...overrides,
  }
}

describe('dynamic per-request pricing summaries', () => {
  test('formats a scalar tier with the enabled group ratio', () => {
    const model = createModel()
    const groupRatio = getDynamicDisplayGroupRatio(model, { 'Video-t': 1.5 })
    const summary = getDynamicPricingSummary(model, {
      tokenUnit: 'M',
      groupRatioMultiplier: groupRatio,
    })

    assert.equal(groupRatio, 1.5)
    assert.equal(hasDynamicRequestPrices(model), true)
    assert.deepEqual(
      summary?.requestEntries.map(({ label, value }) => ({ label, value })),
      [{ label: 'resolution', value: 0.2 }]
    )
    assert.match(summary?.requestEntries[0]?.formatted || '', /0\.3(?:0+)?/)
    assert.equal(summary?.primaryEntries.length, 0)
  })

  test('keeps literal resolution tiers and their individual prices', () => {
    const model = createModel({
      model_name: 'veo3.1-fast-t',
      billing_expr:
        'param("resolution") == "4k" ? tier("4k", 2.1) : ' +
        'param("resolution") == "1080p" ? tier("1080p", 0.75) : ' +
        'tier("720p", 0.65)',
    })
    const summary = getDynamicPricingSummary(model, {
      tokenUnit: 'M',
      groupRatioMultiplier: 1.5,
    })

    assert.deepEqual(
      summary?.requestEntries.map(({ label, value }) => ({ label, value })),
      [
        { label: '4k', value: 2.1 },
        { label: '1080p', value: 0.75 },
        { label: '720p', value: 0.65 },
      ]
    )
  })

  test('does not reclassify token-based tier expressions', () => {
    const model = createModel({
      model_name: 'token-model',
      billing_expr: 'tier("default", p * 0.5 + c * 1.5)',
    })
    const summary = getDynamicPricingSummary(model, { tokenUnit: 'M' })

    assert.equal(hasDynamicRequestPrices(model), false)
    assert.equal(summary?.requestEntries.length, 0)
    assert.equal(summary?.primaryEntries.length, 2)
  })
})
