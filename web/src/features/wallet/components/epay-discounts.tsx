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
import { ChevronDown } from 'lucide-react'
import { useState } from 'react'
import { Trans, useTranslation } from 'react-i18next'

import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

import { getDiscountLabel } from '../lib'
import type { EpayBand, TopupInfo } from '../types'

type Props = {
  bands: EpayBand[]
  current?: EpayBand
  price?: number
  groups?: TopupInfo['epay_display_groups']
}

const effective = (price: number, ratio: number) =>
  `${(price * ratio).toFixed(6).replace(/(\.\d{2}.*?)0+$/, '$1')}×`

export function EpayDiscounts({
  bands,
  current,
  price = 1,
  groups = [],
}: Props) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [name, setName] = useState('')
  const group = groups.find((g) => g.name === name) ?? groups[0]
  const grid = cn(
    'grid items-center gap-1 px-1 text-center tabular-nums @lg:px-2 @lg:gap-3',
    group
      ? 'grid-cols-[1.55fr_1.07fr_.65fr_.85fr] @lg:grid-cols-[1.5fr_1.2fr_1fr_1fr_1fr]'
      : 'grid-cols-[1.5fr_1fr_1fr]'
  )
  const currentPrice = current && current.rate * price
  const cost =
    group && currentPrice !== undefined ? currentPrice * group.ratio : 0
  return (
    <Collapsible
      defaultOpen
      className='@container rounded-xl border px-2 sm:px-4'
    >
      <div className='relative flex min-w-0 items-center gap-2 py-3 pr-5'>
        <CollapsibleTrigger className='group flex shrink-0 items-center text-sm font-medium'>
          {t('Top-up discounts')}
          <ChevronDown className='text-muted-foreground absolute right-0 size-4 transition-transform group-data-[panel-open]:rotate-180' />
        </CollapsibleTrigger>
        {group && (
          <Select
            items={groups.map((g) => ({
              value: g.name,
              label: `${g.name}  ${g.ratio}×`,
            }))}
            value={group.name}
            onValueChange={(v) => {
              if (v !== null) setName(v)
            }}
          >
            <SelectTrigger
              aria-label={t('Display group')}
              size='sm'
              className='bg-muted/50 max-w-full min-w-0 text-xs @lg:text-sm'
            >
              <SelectValue className='min-w-0'>
                <span className='truncate'>{group.name}</span>
                <span className='font-medium text-emerald-700 dark:text-emerald-400'>
                  {group.ratio}×
                </span>
              </SelectValue>
            </SelectTrigger>
            <SelectContent alignItemWithTrigger={false}>
              {groups.map((g) => (
                <SelectItem key={g.name} value={g.name}>
                  {g.name} · {g.ratio}×
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )}
      </div>
      <CollapsibleContent className='pb-3'>
        <div
          className={cn(
            grid,
            'text-muted-foreground mb-1 border-b pb-2 text-[11px] @lg:text-xs'
          )}
        >
          <span className='text-left'>{t('Topup Amount')}</span>
          <span>
            {t('Recharge ratio')}{' '}
            <span className='block text-[10px] @2xl:inline'>CNY : USD</span>
          </span>
          <span className={cn(!group && 'text-right')}>{t('Discount')}</span>
          {group && (
            <>
              <span className='hidden @lg:block'>{t('Usage multiplier')}</span>
              <span className='text-right'>{t('Effective multiplier')}</span>
            </>
          )}
        </div>
        <ul className='space-y-1 text-[11px] @xs:text-xs @lg:text-sm'>
          {bands.map((band, index) => {
            const cost = band.rate * price
            return (
              <li
                key={band.min}
                aria-current={band === current}
                className={cn(
                  grid,
                  'rounded-md py-1.5 wrap-anywhere aria-current:bg-emerald-500/10 aria-current:font-semibold'
                )}
              >
                <span className='text-left'>
                  {index === bands.length - 1
                    ? t('${{amount}} and above', {
                        amount: formatNumber(band.min, locale),
                      })
                    : `$${formatNumber(band.min, locale)} – $${formatNumber(band.max, locale)}`}
                </span>
                <span>{cost > 0 ? `1.00:${(1 / cost).toFixed(2)}` : '—'}</span>
                <span
                  className={cn(
                    'text-green-700 dark:text-green-500',
                    !group && 'text-right'
                  )}
                >
                  <span className='hidden @lg:inline'>
                    {getDiscountLabel(band.rate, t) || '0%'}
                  </span>
                  <span className='@lg:hidden'>
                    {Math.round((1 - band.rate) * 100)}%
                  </span>
                </span>
                {group && (
                  <>
                    <span className='hidden @lg:block'>{group.ratio}×</span>
                    <span className='text-right font-semibold text-emerald-700 dark:text-emerald-400'>
                      {effective(cost, group.ratio)}
                    </span>
                  </>
                )}
              </li>
            )
          })}
        </ul>
        {group && currentPrice !== undefined && (
          <p className='mt-2 border-t pt-2 text-xs tabular-nums @lg:text-sm'>
            {t('Effective multiplier')} = {Number(currentPrice.toFixed(6))} ×{' '}
            {group.ratio} ={' '}
            <strong className='text-emerald-700 dark:text-emerald-400'>
              {effective(currentPrice, group.ratio)}
            </strong>
          </p>
        )}
        {cost > 0 && Number.isFinite(cost) && Number.isFinite(1 / cost) && (
          <p className='mt-1 text-xs leading-relaxed tabular-nums @lg:text-sm'>
            <Trans
              t={t}
              i18nKey='At this tier and group rate, <strong>¥{{cost}}</strong> covers $1.00 of API usage. ¥1 covers about <strong>${{credit}}</strong>.'
              values={{
                cost: cost.toLocaleString(locale, {
                  minimumFractionDigits: 2,
                  maximumFractionDigits: 6,
                }),
                credit: (1 / cost).toLocaleString(locale, {
                  minimumFractionDigits: 2,
                  maximumFractionDigits: 2,
                }),
              }}
              components={{ strong: <strong className='whitespace-nowrap' /> }}
            />
          </p>
        )}
        <p className='text-muted-foreground mt-2 text-xs leading-relaxed'>
          {t(
            'The discount applies to the full USD top-up. A higher tier may cost less. Invoice fees are extra.'
          )}{' '}
          {group && t('Switching the displayed group does not change billing.')}
        </p>
      </CollapsibleContent>
    </Collapsible>
  )
}
