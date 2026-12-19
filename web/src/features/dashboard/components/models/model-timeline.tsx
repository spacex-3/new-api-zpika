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
import { useQuery } from '@tanstack/react-query'
import { VChart } from '@visactor/react-vchart'
import { ArrowLeft } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Select,
  SelectTrigger,
  SelectContent,
  SelectItem,
  SelectValue,
} from '@/components/ui/select'
import { useTheme } from '@/context/theme-provider'
import { getUserQuotaDates } from '@/features/dashboard/api'
import {
  customerSeries,
  getDashboardChartColors,
  renderQuotaCompat,
} from '@/features/dashboard/lib/charts'
import { getDefaultDays } from '@/features/dashboard/lib/filters'
import type {
  DashboardFilters,
  ProcessedChartData,
  QuotaDataItem,
} from '@/features/dashboard/types'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatPercent } from '@/lib/format'
import { ROLE } from '@/lib/roles'
import { requireServerSuccess } from '@/lib/server-error-message'
import { computeTimeRange, type TimeGranularity } from '@/lib/time'
import { VCHART_OPTION } from '@/lib/vchart'
import { useAuthStore } from '@/stores/auth-store'

type Props = {
  data: QuotaDataItem[]
  filters?: DashboardFilters
  granularity: TimeGranularity
  metric: 'quota' | 'count'
  spec: ProcessedChartData['spec_line']
}

export function ModelTimeline({
  data,
  filters,
  granularity,
  metric,
  spec,
}: Props) {
  const { t, i18n } = useTranslation()
  const { resolvedTheme } = useTheme()
  const user = useAuthStore((s) => s.auth.user)
  const admin = !!user && user.role >= ROLE.ADMIN
  const [selected, setSelected] = useState('')
  const models = useMemo(
    () =>
      [
        ...new Set(
          data
            .map((row) => row.model_name)
            .filter((name): name is string => !!name)
        ),
      ].sort(),
    [data]
  )
  const model = admin && models.includes(selected) ? selected : ''
  const range = useMemo(
    () =>
      computeTimeRange(
        getDefaultDays(granularity),
        filters?.start_timestamp,
        filters?.end_timestamp
      ),
    [filters, granularity]
  )
  const params = { ...range, username: filters?.username, model_name: model }
  const query = useQuery({
    queryKey: ['model-customers', user?.id, params],
    enabled: !!model,
    queryFn: async ({ signal }) =>
      requireServerSuccess(await getUserQuotaDates(params, true, signal)).data,
    staleTime: 30000,
    gcTime: 60000,
    retry: false,
    meta: { errorToast: false },
  })
  const other = t('Other')
  const series = useMemo(
    () =>
      customerSeries(
        query.data ?? [],
        granularity,
        metric,
        other,
        query.data ? data : []
      ),
    [query.data, granularity, metric, other, data]
  )
  const theme = resolvedTheme === 'dark' ? 'dark' : 'light'
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const format = (value: number) =>
    metric === 'quota' ? renderQuotaCompat(value) : formatNumber(value, locale)
  const colors = getDashboardChartColors(series.names.length)
  const unit =
    metric === 'quota' ? t('Quota Distribution') : t('Call Count Distribution')
  function pick(name: unknown) {
    if (typeof name === 'string' && models.includes(name)) setSelected(name)
  }
  const overview = (
    <VChart
      spec={{
        ...spec,
        theme,
        background: 'transparent',
        ...(admin && {
          legends: { ...spec.legends, selectMode: 'single', filter: false },
        }),
      }}
      option={VCHART_OPTION}
      onLegendItemClick={
        admin
          ? (event: {
              value?: string[]
              event?: { detail?: { data?: { label?: string } } }
            }) => pick(event.event?.detail?.data?.label ?? event.value?.[0])
          : undefined
      }
      onClick={
        admin
          ? (event: { datum?: { Model?: unknown; type?: unknown } }) =>
              pick(event.datum?.Model ?? event.datum?.type)
          : undefined
      }
    />
  )
  if (!admin || !models.length) return overview
  function detail() {
    if (query.isError) {
      return (
        <div
          role='alert'
          className='flex h-full items-center justify-center gap-2'
        >
          {t('Loading failed')}
          <Button variant='outline' size='sm' onClick={() => query.refetch()}>
            {t('Retry')}
          </Button>
        </div>
      )
    }
    if (query.isPending || !series.names.length) {
      return (
        <div
          role='status'
          className='text-muted-foreground flex h-full items-center justify-center'
        >
          {query.isPending ? t('Loading') : t('No data available')}
        </div>
      )
    }
    return (
      <VChart
        key={model}
        option={VCHART_OPTION}
        spec={{
          type: 'bar',
          theme,
          background: 'transparent',
          stack: true,
          xField: 'Time',
          yField: 'Display',
          seriesField: 'Customer',
          data: [
            {
              id: 'customers',
              values: series.values.map((row) => ({
                ...row,
                Display: row.Value / series.divisor,
              })),
            },
          ],
          color: {
            type: 'ordinal',
            domain: series.names,
            range: series.names.map((name, i) =>
              name === other ? '#98a2b3' : colors[i]
            ),
          },
          legends: { visible: true, orient: 'bottom', select: false },
          tooltip: {
            activeType: ['dimension'],
            dimension: {
              content: [
                {
                  key: (row: Record<string, unknown>) => row.Customer,
                  value: (row: Record<string, unknown>) => row.Value,
                },
              ],
              updateContent: (
                items: Array<{
                  key: string
                  value: number | string
                  datum?: { total: number }
                }>
              ) => {
                const total = items[0]?.datum?.total ?? 0
                const lines = items
                  .filter((item) => Number(item.value) > 0)
                  .sort((a, b) => {
                    if (a.key === other) return 1
                    if (b.key === other) return -1
                    return Number(b.value) - Number(a.value)
                  })
                  .map((item) => ({
                    ...item,
                    value: `${format(Number(item.value))}  ·  ${formatPercent(
                      total ? (Number(item.value) * 100) / total : 0
                    )}`,
                  }))
                return [{ key: t('Total:'), value: format(total) }, ...lines]
              },
            },
          },
        }}
      />
    )
  }
  return (
    <div className='flex h-full min-w-0 flex-col'>
      <div className='flex items-center gap-2 px-2 pb-1'>
        {model && (
          <Button variant='ghost' size='sm' onClick={() => setSelected('')}>
            <ArrowLeft />
            {t('All models')}
          </Button>
        )}
        <Select
          items={models.map((value) => ({ value, label: value }))}
          value={model || null}
          onValueChange={(value) => pick(value)}
        >
          <SelectTrigger
            size='sm'
            aria-label={`${unit} · ${t('Model')}`}
            className='max-w-56 min-w-0'
          >
            <SelectValue placeholder={t('All models')} />
          </SelectTrigger>
          <SelectContent>
            {models.map((name) => (
              <SelectItem key={name} value={name}>
                {name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        {model && !!series.total && (
          <span className='text-muted-foreground shrink-0 text-xs'>
            {format(series.total)}
          </span>
        )}
      </div>
      <div className='min-h-0 flex-1'>{model ? detail() : overview}</div>
    </div>
  )
}
