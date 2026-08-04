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
import { formatBillingCurrencyFromUSD } from '@/lib/currency'
import { TOKEN_UNIT_DIVISORS } from '../constants'
import type { PricingModel, TokenUnit } from '../types'
import {
  BILLING_PRICING_VARS,
  parseTiersFromExpr,
  splitBillingExprAndRequestRules,
  tryParseRequestRuleExpr,
  type BillingVar,
  type ParsedTier,
} from './billing-expr'

export type DynamicPriceOptions = {
  tokenUnit: TokenUnit
  showRechargePrice?: boolean
  priceRate?: number
  usdExchangeRate?: number
  groupRatioMultiplier?: number
}

export type DynamicPriceEntry = {
  key: string
  field: string
  label: string
  shortLabel: string
  value: number
  formatted: string
  variable: BillingVar
}

export type DynamicRequestPriceEntry = {
  key: string
  label: string
  value: number
  formatted: string
}

export type DynamicPricingSummary = {
  tiers: ParsedTier[]
  tier: ParsedTier | null
  tierCount: number
  hasRequestRules: boolean
  isSpecialExpression: boolean
  rawExpression: string
  entries: DynamicPriceEntry[]
  requestEntries: DynamicRequestPriceEntry[]
  primaryEntries: DynamicPriceEntry[]
  secondaryEntries: DynamicPriceEntry[]
}

export type RequestDurationPriceEntry = {
  label: string
  formula: string
}

type StaticDurationRule = {
  label: string
  coefficient: number
  usesCeil?: boolean
}

function normalizePricingModelName(modelName: string): string {
  return modelName.trim().toLowerCase()
}

const PRIMARY_DYNAMIC_FIELDS = new Set(['inputPrice', 'outputPrice'])

export function isDynamicPricingModel(model: PricingModel): boolean {
  return model.billing_mode === 'tiered_expr' && Boolean(model.billing_expr)
}

export function getDynamicDisplayGroupRatio(
  model: PricingModel,
  groupRatios: Record<string, number> = model.group_ratio || {}
): number {
  const groups = Array.isArray(model.enable_groups) ? model.enable_groups : []
  if (groups.length === 0) return 1

  let minRatio = Number.POSITIVE_INFINITY
  for (const group of groups) {
    const ratio = groupRatios[group]
    if (ratio !== undefined && ratio < minRatio) {
      minRatio = ratio
    }
  }

  return minRatio === Number.POSITIVE_INFINITY ? 1 : minRatio
}

function applyRechargeRate(
  price: number,
  showWithRecharge: boolean,
  priceRate: number,
  usdExchangeRate: number
): number {
  if (!showWithRecharge) return price
  return (price * priceRate) / usdExchangeRate
}

export function formatDynamicUnitPrice(
  valuePerMillionTokens: number,
  options: DynamicPriceOptions
): string {
  const groupRatio = options.groupRatioMultiplier ?? 1
  const priceRate = options.priceRate ?? 1
  const usdExchangeRate = options.usdExchangeRate ?? 1
  const priceUSD =
    (valuePerMillionTokens * groupRatio) /
    TOKEN_UNIT_DIVISORS[options.tokenUnit]
  const displayPrice = applyRechargeRate(
    priceUSD,
    options.showRechargePrice ?? false,
    priceRate,
    usdExchangeRate
  )

  return formatBillingCurrencyFromUSD(displayPrice, {
    digitsLarge: 4,
    digitsSmall: 6,
    abbreviate: false,
  })
}

export function getDynamicPricingTiers(model: PricingModel): ParsedTier[] {
  if (!isDynamicPricingModel(model)) return []
  const { billingExpr } = splitBillingExprAndRequestRules(
    model.billing_expr || ''
  )
  return parseTiersFromExpr(billingExpr)
}

export function hasDynamicRequestPrices(model: PricingModel): boolean {
  return getDynamicPricingTiers(model).some((tier) => {
    const requestPrice = Number(tier.requestPrice)
    return Number.isFinite(requestPrice) && requestPrice > 0
  })
}

export function hasDynamicRequestRules(model: PricingModel): boolean {
  if (!isDynamicPricingModel(model)) return false
  const { requestRuleExpr } = splitBillingExprAndRequestRules(
    model.billing_expr || ''
  )
  return Boolean(tryParseRequestRuleExpr(requestRuleExpr || '')?.length)
}

export function getDynamicPriceEntries(
  tier: ParsedTier | null,
  options: DynamicPriceOptions
): DynamicPriceEntry[] {
  if (!tier) return []

  return BILLING_PRICING_VARS.flatMap((variable) => {
    if (!variable.field) return []
    const value = Number(tier[variable.field])
    if (!Number.isFinite(value) || value <= 0) return []

    return [
      {
        key: variable.key,
        field: variable.field,
        label: variable.label,
        shortLabel: variable.shortLabel,
        value,
        formatted: formatDynamicUnitPrice(value, options),
        variable,
      },
    ]
  }).sort((a, b) => {
    const aPrimary = PRIMARY_DYNAMIC_FIELDS.has(a.field)
    const bPrimary = PRIMARY_DYNAMIC_FIELDS.has(b.field)
    if (aPrimary !== bPrimary) return aPrimary ? -1 : 1
    return 0
  })
}

export function getDynamicPricingSummary(
  model: PricingModel,
  options: DynamicPriceOptions
): DynamicPricingSummary | null {
  if (!isDynamicPricingModel(model)) return null

  const tiers = getDynamicPricingTiers(model)
  const tier = tiers[0] || null
  const entries = getDynamicPriceEntries(tier, options)
  const requestEntries = tiers.flatMap((currentTier, index) => {
    const requestPrice = Number(currentTier.requestPrice)
    if (!Number.isFinite(requestPrice) || requestPrice <= 0) return []

    return [
      {
        key: `${currentTier.label || 'tier'}-${index}`,
        label: currentTier.label || `Tier ${index + 1}`,
        value: requestPrice,
        formatted: formatDynamicRequestPrice(requestPrice, options),
      },
    ]
  })
  const rawExpression = model.billing_expr || ''

  return {
    tiers,
    tier,
    tierCount: tiers.length,
    hasRequestRules: hasDynamicRequestRules(model),
    isSpecialExpression: rawExpression.trim().length > 0 && tiers.length === 0,
    rawExpression,
    entries,
    requestEntries,
    primaryEntries: entries.filter((entry) =>
      PRIMARY_DYNAMIC_FIELDS.has(entry.field)
    ),
    secondaryEntries: entries.filter(
      (entry) => !PRIMARY_DYNAMIC_FIELDS.has(entry.field)
    ),
  }
}

export function formatDynamicRequestPrice(
  valueUSD: number,
  options: Omit<DynamicPriceOptions, 'tokenUnit'>
): string {
  const groupRatio = options.groupRatioMultiplier ?? 1
  const priceRate = options.priceRate ?? 1
  const usdExchangeRate = options.usdExchangeRate ?? 1
  const displayPrice = applyRechargeRate(
    valueUSD * groupRatio,
    options.showRechargePrice ?? false,
    priceRate,
    usdExchangeRate
  )

  return formatBillingCurrencyFromUSD(displayPrice, {
    digitsLarge: 4,
    digitsSmall: 6,
    abbreviate: false,
  })
}

function extractDurationUnitPrice(body: string): {
  coefficient: number
  usesCeil: boolean
} | null {
  const normalized = body.replace(/\s+/g, ' ').trim()
  const patterns = [
    /ceil\(\s*param\("duration"\)\s*\*\s*([\d.]+)\s*\)/,
    /ceil\(\s*([\d.]+)\s*\*\s*param\("duration"\)\s*\)/,
    /param\("duration"\)\s*\*\s*([\d.]+)/,
    /([\d.]+)\s*\*\s*param\("duration"\)/,
  ]
  for (const pattern of patterns) {
    const match = normalized.match(pattern)
    if (!match) continue
    return {
      coefficient: Number(match[1]),
      usesCeil: normalized.includes('ceil('),
    }
  }
  return null
}

function scanTierCalls(expr: string): Array<{ label: string; body: string }> {
  const entries: Array<{ label: string; body: string }> = []
  let index = 0

  while (index < expr.length) {
    const start = expr.indexOf('tier("', index)
    if (start === -1) break

    const labelStart = start + 6
    const labelEnd = expr.indexOf('"', labelStart)
    if (labelEnd === -1) break

    const commaIndex = expr.indexOf(',', labelEnd)
    if (commaIndex === -1) break

    let depth = 0
    let cursor = commaIndex + 1
    for (; cursor < expr.length; cursor += 1) {
      const char = expr[cursor]
      if (char === '(') depth += 1
      if (char === ')') {
        if (depth === 0) break
        depth -= 1
      }
    }

    if (cursor >= expr.length) break

    entries.push({
      label: expr.slice(labelStart, labelEnd),
      body: expr.slice(commaIndex + 1, cursor).trim(),
    })
    index = cursor + 1
  }

  return entries
}

export function getRequestDurationPricingSummary(
  model: PricingModel,
  options: DynamicPriceOptions
): RequestDurationPriceEntry[] | null {
  if (!isDynamicPricingModel(model) || !model.billing_expr) return null

  const { billingExpr } = splitBillingExprAndRequestRules(model.billing_expr)
  if (!billingExpr.includes('param("duration")')) return null

  const entries: RequestDurationPriceEntry[] = []

  for (const tier of scanTierCalls(billingExpr)) {
    const label = tier.label
    const body = tier.body
    const parsed = extractDurationUnitPrice(body)
    if (!parsed || !Number.isFinite(parsed.coefficient)) continue

    const price = formatDynamicRequestPrice(parsed.coefficient, options)
    entries.push({
      label,
      formula: parsed.usesCeil ? `ceil(seconds × ${price})` : `${price}/sec`,
    })
  }

  return entries.length > 0 ? entries : null
}

function getStaticDurationRules(
  modelName: string
): StaticDurationRule[] | null {
  switch (normalizePricingModelName(modelName)) {
    case 'seedance-2':
      return [
        { label: '480p/720p', coefficient: 1.2 },
        { label: '1080p', coefficient: 2.7, usesCeil: true },
      ]
    case 'seedance-2-fast':
      return [{ label: 'Per second', coefficient: 1.2 }]
    case 'seedance-2-intl':
    case 'seedance-2-intl-fast':
    case 'seedance-2-intl-xl':
    case 'seedance-2-intl-xl-fast':
    case 'seedance-2-official2-fast':
      return [{ label: 'Per second', coefficient: 1.8 }]
    case 'seedance-2-official':
      return [
        { label: '480p/720p', coefficient: 1.8 },
        { label: '1080p', coefficient: 4.2 },
      ]
    case 'seedance-2-official2':
      return [
        { label: '480p/720p', coefficient: 1.8 },
        { label: '1080p', coefficient: 4.2 },
        { label: 'disable_safety_checker', coefficient: 1.8 },
      ]
    case 'grok-imagine-video':
      return [{ label: 'Per second', coefficient: 0.2 }]
    case 'grok-imagine-video-1.5-preview':
      return [{ label: 'Per second', coefficient: 0.3 }]
    default:
      return null
  }
}

export function getEffectiveRequestDurationPricingSummary(
  model: PricingModel,
  options: DynamicPriceOptions
): RequestDurationPriceEntry[] | null {
  const dynamicEntries = getRequestDurationPricingSummary(model, options)
  if (dynamicEntries && dynamicEntries.length > 0) {
    return dynamicEntries
  }

  const staticRules = getStaticDurationRules(model.model_name || '')
  if (!staticRules || staticRules.length === 0) return null

  return staticRules.map((rule) => {
    const price = formatDynamicRequestPrice(rule.coefficient, options)
    return {
      label: rule.label,
      formula: rule.usesCeil ? `ceil(seconds × ${price})` : `${price}/sec`,
    }
  })
}
