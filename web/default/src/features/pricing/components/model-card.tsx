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
import { memo } from 'react'
import { ChevronRight, Copy } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'
import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'
import { StatusBadge } from '@/components/status-badge'
import { DEFAULT_TOKEN_UNIT } from '../constants'
import {
  getDynamicDisplayGroupRatio,
  getDynamicPricingSummary,
  getEffectiveRequestDurationPricingSummary,
} from '../lib/dynamic-price'
import { parseTags } from '../lib/filters'
import { isTokenBasedModel } from '../lib/model-helpers'
import {
  formatGroupPrice,
  formatPrice,
  formatFixedPrice,
  formatRequestPrice,
} from '../lib/price'
import type { PricingModel, TokenUnit } from '../types'
import { ModelPerfBadge, type ModelPerfBadgeData } from './model-perf-badge'

export interface ModelCardProps {
  model: PricingModel
  onClick: () => void
  priceRate?: number
  usdExchangeRate?: number
  tokenUnit?: TokenUnit
  showRechargePrice?: boolean
  selectedGroup?: string
  groupRatios?: Record<string, number>
  perf?: ModelPerfBadgeData
}

export const ModelCard = memo(function ModelCard(props: ModelCardProps) {
  const { t } = useTranslation()
  const { copyToClipboard } = useCopyToClipboard()
  const tokenUnit = props.tokenUnit ?? DEFAULT_TOKEN_UNIT
  const priceRate = props.priceRate ?? 1
  const usdExchangeRate = props.usdExchangeRate ?? 1
  const showRechargePrice = props.showRechargePrice ?? false
  const selectedGroup = props.selectedGroup
  const groupRatios = props.groupRatios || {}
  const selectedGroupRatio =
    selectedGroup && selectedGroup in groupRatios
      ? groupRatios[selectedGroup]
      : 1
  const dynamicGroupRatio =
    selectedGroup && selectedGroup in groupRatios
      ? groupRatios[selectedGroup]
      : getDynamicDisplayGroupRatio(props.model, groupRatios)
  const isTokenBased = isTokenBasedModel(props.model)
  const tokenUnitLabel = tokenUnit === 'K' ? '1K' : '1M'
  const tags = parseTags(props.model.tags)
  const groups = props.model.enable_groups || []
  const endpoints = props.model.supported_endpoint_types || []
  const vendorIcon = props.model.vendor_icon
    ? getLobeIcon(props.model.vendor_icon, 28)
    : null
  const initial = props.model.model_name?.charAt(0).toUpperCase() || '?'
  const normalizedModelName = (props.model.model_name || '')
    .trim()
    .toLowerCase()
  const fixedGrokDuration = normalizedModelName.match(
    /^grok-video(?:-1\.5-preview)?-(10|15)s$/
  )?.[1]
  const isDynamicPricing =
    props.model.billing_mode === 'tiered_expr' &&
    Boolean(props.model.billing_expr)
  const hasCachedPrice = isTokenBased && props.model.cache_ratio != null
  const dynamicSummary = isDynamicPricing
    ? getDynamicPricingSummary(props.model, {
        tokenUnit,
        showRechargePrice,
        priceRate,
        usdExchangeRate,
        groupRatioMultiplier: dynamicGroupRatio,
      })
    : null
  const requestDurationSummary = getEffectiveRequestDurationPricingSummary(
    props.model,
    {
      tokenUnit,
      showRechargePrice,
      priceRate,
      usdExchangeRate,
      groupRatioMultiplier: selectedGroupRatio,
    }
  )
  let pricingModeLabel = t('Per Request')
  if (dynamicSummary && dynamicSummary.requestEntries.length > 0) {
    pricingModeLabel = t('Per Request')
  } else if (isTokenBased) {
    pricingModeLabel = t('Token-based')
  } else if (requestDurationSummary && requestDurationSummary.length > 0) {
    pricingModeLabel = 'Per Second'
  } else if (isDynamicPricing) {
    pricingModeLabel = t('Dynamic Pricing')
  }
  const description =
    normalizedModelName === 'grok-imagine-video'
      ? 'Text-to-video and image-to-video. Supports up to 15 seconds.'
      : normalizedModelName === 'grok-imagine-video-1.5-preview'
        ? 'Image-to-video only. Requires one starting image. Supports up to 15 seconds.'
        : normalizedModelName === 'grok-video-10s' ||
            normalizedModelName === 'grok-video-15s'
          ? `Fixed-duration wrapper for Grok Imagine Video. Supports text-to-video and image-to-video. Locked to ${fixedGrokDuration}s.`
          : normalizedModelName === 'grok-video-1.5-preview-10s' ||
              normalizedModelName === 'grok-video-1.5-preview-15s'
            ? `Fixed-duration wrapper for Grok Imagine Video 1.5 Preview. Image-to-video only. Locked to ${fixedGrokDuration}s.`
            : props.model.description || t('No description available.')

  const primaryGroup = groups[0]
  const bottomTags = [...endpoints.slice(0, 2), ...tags.slice(0, 2)]
  const hiddenCount =
    Math.max(groups.length - 1, 0) +
    Math.max(endpoints.length - 2, 0) +
    Math.max(tags.length - 2, 0)

  const renderTokenPrice = (type: 'input' | 'output' | 'cache') =>
    selectedGroup
      ? formatGroupPrice(
          props.model,
          selectedGroup,
          type,
          tokenUnit,
          showRechargePrice,
          priceRate,
          usdExchangeRate,
          groupRatios
        )
      : formatPrice(
          props.model,
          type,
          tokenUnit,
          showRechargePrice,
          priceRate,
          usdExchangeRate
        )

  const handleCopy = (e: React.MouseEvent) => {
    e.stopPropagation()
    copyToClipboard(props.model.model_name || '')
  }

  return (
    <div
      className={cn(
        'group relative flex flex-col rounded-xl border p-3 transition-colors sm:p-5',
        'hover:bg-muted/20'
      )}
    >
      {/* Header: icon + name + price + actions */}
      <div className='flex items-start justify-between gap-2.5 sm:gap-3'>
        <div className='flex min-w-0 items-start gap-2.5 sm:gap-3'>
          <div className='bg-muted/40 flex size-9 shrink-0 items-center justify-center rounded-lg sm:size-10 sm:rounded-xl'>
            {vendorIcon || (
              <span className='text-muted-foreground text-sm font-bold'>
                {initial}
              </span>
            )}
          </div>
          <div className='min-w-0'>
            <h3 className='text-foreground truncate font-mono text-[15px] leading-tight font-bold'>
              {props.model.model_name}
            </h3>
            <div className='mt-0.5 flex flex-wrap items-baseline gap-x-2 gap-y-0.5 text-xs sm:mt-1 sm:gap-x-3'>
              {dynamicSummary ? (
                dynamicSummary.isSpecialExpression ? (
                  requestDurationSummary &&
                  requestDurationSummary.length > 0 ? (
                    <>
                      {requestDurationSummary.slice(0, 2).map((entry) => (
                        <span
                          key={entry.label}
                          className='text-muted-foreground whitespace-nowrap'
                        >
                          {entry.label}{' '}
                          <span className='text-foreground font-mono font-semibold'>
                            {entry.formula}
                          </span>
                        </span>
                      ))}
                    </>
                  ) : (
                    <span className='min-w-0'>
                      <span className='text-amber-700 dark:text-amber-300'>
                        {t('Special billing expression')}
                      </span>
                      <code className='text-muted-foreground/70 mt-0.5 line-clamp-1 block font-mono text-[11px] break-all'>
                        {dynamicSummary.rawExpression}
                      </code>
                    </span>
                  )
                ) : dynamicSummary.requestEntries.length > 0 ? (
                  <>
                    {dynamicSummary.requestEntries.slice(0, 2).map((entry) => (
                      <span
                        key={entry.key}
                        className='text-muted-foreground whitespace-nowrap'
                      >
                        {dynamicSummary.requestEntries.length > 1 && (
                          <span>{entry.label} </span>
                        )}
                        <span className='text-foreground font-mono font-semibold'>
                          {entry.formatted}
                        </span>{' '}
                        / {t('request')}
                      </span>
                    ))}
                  </>
                ) : dynamicSummary.primaryEntries.length > 0 ? (
                  <>
                    {dynamicSummary.primaryEntries.map((entry) => (
                      <span
                        key={entry.key}
                        className='text-muted-foreground whitespace-nowrap'
                      >
                        {t(entry.shortLabel)}{' '}
                        <span className='text-foreground font-mono font-semibold'>
                          {entry.formatted}
                        </span>
                        /{tokenUnitLabel}
                      </span>
                    ))}
                  </>
                ) : (
                  <span className='text-muted-foreground text-xs'>
                    {t('Dynamic Pricing')}
                  </span>
                )
              ) : isTokenBased ? (
                <>
                  <span className='text-muted-foreground whitespace-nowrap'>
                    {t('Input')}{' '}
                    <span className='text-foreground font-mono font-semibold'>
                      {renderTokenPrice('input')}
                    </span>
                    /{tokenUnitLabel}
                  </span>
                  <span className='text-muted-foreground whitespace-nowrap'>
                    {t('Output')}{' '}
                    <span className='text-foreground font-mono font-semibold'>
                      {renderTokenPrice('output')}
                    </span>
                    /{tokenUnitLabel}
                  </span>
                  {hasCachedPrice && (
                    <span className='text-muted-foreground/60 whitespace-nowrap'>
                      {t('Cached')}{' '}
                      <span className='font-mono'>
                        {renderTokenPrice('cache')}
                      </span>
                    </span>
                  )}
                </>
              ) : (
                <span className='text-muted-foreground whitespace-nowrap'>
                  <span className='text-foreground font-mono font-semibold'>
                    {selectedGroup
                      ? formatFixedPrice(
                          props.model,
                          selectedGroup,
                          showRechargePrice,
                          priceRate,
                          usdExchangeRate,
                          groupRatios
                        )
                      : formatRequestPrice(
                          props.model,
                          showRechargePrice,
                          priceRate,
                          usdExchangeRate
                        )}
                  </span>{' '}
                  / {t('request')}
                </span>
              )}
            </div>
          </div>
        </div>

        <div className='flex shrink-0 items-center gap-1.5'>
          <button
            type='button'
            onClick={props.onClick}
            className='text-muted-foreground hover:text-foreground hover:bg-muted inline-flex items-center gap-1 rounded-md border px-2 py-1 text-xs transition-colors sm:px-2.5 sm:py-1.5'
          >
            {t('Details')}
            <ChevronRight className='size-3.5' />
          </button>
          <button
            type='button'
            onClick={handleCopy}
            className='text-muted-foreground hover:text-foreground hover:bg-muted rounded-md border p-1.5 transition-colors'
            title={t('Copy')}
          >
            <Copy className='size-3.5' />
          </button>
        </div>
      </div>

      {/* Description */}
      <p className='text-muted-foreground mt-2 line-clamp-1 flex-1 text-[13px] leading-relaxed sm:mt-4 sm:line-clamp-2 sm:min-h-[2.5rem]'>
        {description}
      </p>

      {/* Footer: left metadata and right performance summary share row alignment */}
      <div className='mt-2 grid grid-cols-[minmax(0,1fr)_auto] items-start gap-x-2 gap-y-1 sm:mt-4'>
        <div className='flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1'>
          {primaryGroup && (
            <span className='text-muted-foreground text-xs font-medium'>
              {primaryGroup} {t('Groups')}
            </span>
          )}
          <span className='text-muted-foreground text-xs font-medium'>
            {pricingModeLabel}
          </span>
          {isDynamicPricing && (
            <StatusBadge
              label={t('Dynamic Pricing')}
              variant='warning'
              copyable={false}
              size='sm'
            />
          )}
        </div>
        <ModelPerfBadge perf={props.perf} className='row-span-2 self-start' />

        <div className='flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-0.5 sm:gap-x-3 sm:gap-y-1'>
          {bottomTags.map((item) => (
            <span key={item} className='text-muted-foreground/70 text-xs'>
              {item}
            </span>
          ))}
          <span className='text-muted-foreground/50 text-xs'>
            {tokenUnitLabel}
          </span>
          {hiddenCount > 0 && (
            <span className='text-muted-foreground/40 text-xs'>
              +{hiddenCount}
            </span>
          )}
        </div>
      </div>
    </div>
  )
})
