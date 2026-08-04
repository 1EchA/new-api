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
import { QUOTA_TYPES, SORT_OPTIONS } from '../constants'
import type { PricingModel } from '../types'
import { filterByQuotaType, sortModels } from './filters.ts'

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

describe('dynamic per-request model filtering and sorting', () => {
  test('classifies scalar request tiers as request-priced models', () => {
    const model = createModel()

    assert.deepEqual(filterByQuotaType([model], QUOTA_TYPES.TOKEN), [])
    assert.deepEqual(filterByQuotaType([model], QUOTA_TYPES.REQUEST), [model])
  })

  test('sorts by the lowest request tier instead of the fallback token ratio', () => {
    const dynamicModel = createModel()
    const fixedModel = createModel({
      id: 2,
      model_name: 'fixed-request-model',
      quota_type: 1,
      model_price: 0.5,
      billing_mode: undefined,
      billing_expr: undefined,
    })

    assert.deepEqual(
      sortModels([fixedModel, dynamicModel], SORT_OPTIONS.PRICE_LOW).map(
        (model) => model.model_name
      ),
      ['grok-video-3-t', 'fixed-request-model']
    )
  })
})
