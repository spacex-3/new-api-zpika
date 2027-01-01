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
import { useTranslation } from 'react-i18next'

import { MultiSelect } from '@/components/multi-select'
import {
  FormItem,
  FormLabel,
  FormDescription,
  FormControl,
} from '@/components/ui/form'

import { safeJsonParseWithValidation } from '../utils/json-parser'
import { isObjectRecord } from '../utils/json-validators'

function prices(raw: string) {
  return safeJsonParseWithValidation<Record<string, unknown>>(raw, {
    fallback: {},
    validator: isObjectRecord,
    silent: true,
  })
}

export function EpayGroupPicker({
  ratios,
  tiers,
  price,
  selected,
  onChange,
}: {
  ratios: string
  tiers: string
  price: number
  selected: string[]
  onChange: (v: string[]) => void
}) {
  const { t } = useTranslation()
  const groups = prices(ratios)
  const options = Object.entries(groups)
    .filter(([name, rate]) => name !== 'auto' && Number.isFinite(rate))
    .map(([name, rate]) => ({ label: name, value: name, hint: `${rate}×` }))
  const discounts = prices(tiers)
  const threshold = Math.max(
    ...Object.keys(discounts)
      .map(Number)
      .filter((v) => v <= 300)
  )
  const cost = Number(discounts[threshold]) * price
  return (
    <FormItem className='min-w-0 rounded-lg border p-3'>
      <FormLabel>{t('Wallet display groups')}</FormLabel>
      <FormDescription>
        {t(
          'Choose groups in display order. The wallet uses each customer’s current rates. Clear all to hide.'
        )}
      </FormDescription>
      <div className='grid min-w-0 items-start gap-4 md:grid-cols-2'>
        <FormControl>
          <MultiSelect
            id='epay-display-groups'
            options={options}
            selected={selected}
            onChange={onChange}
          />
        </FormControl>
        {selected.length > 0 && (
          <div className='grid min-w-0 grid-cols-[1fr_auto_auto] gap-x-3 gap-y-2 text-sm tabular-nums'>
            <span className='text-muted-foreground'>{t('Group name')}</span>
            <span className='text-muted-foreground text-right'>
              {t('Usage multiplier')}
            </span>
            <span className='text-muted-foreground text-right'>
              {t('Effective multiplier')}
            </span>
            {selected.map((name) => {
              const rate = Number(groups[name])
              return (
                <div key={name} className='contents'>
                  <span className='truncate'>{name}</span>
                  <span className='text-right'>
                    {Number.isFinite(rate) ? `${rate}×` : '—'}
                  </span>
                  <span className='text-right font-medium text-emerald-700 dark:text-emerald-400'>
                    {Number.isFinite(cost * rate) && cost > 0
                      ? `${(cost * rate).toFixed(6).replace(/(\.\d{2}.*?)0+$/, '$1')}×`
                      : '—'}
                  </span>
                </div>
              )
            })}
            <p className='text-muted-foreground col-span-3 text-xs'>
              {t('Preview for a $300 top-up at standard group rates.')}
            </p>
          </div>
        )}
      </div>
    </FormItem>
  )
}
