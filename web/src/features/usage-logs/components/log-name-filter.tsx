import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ComboboxInput } from '@/components/ui/combobox-input'
import { useDebounce } from '@/hooks/use-debounce'
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

import type { CommonFilters } from '../types'
import { useLogsViewScope, useUsageLogsContext } from './usage-logs-provider'

type Props = {
  task?: boolean
  field: 'username' | 'model_name' | 'token_name' | 'channel'
  range: CommonFilters
  value?: string
  onChange: (value: string) => void
  onKeyDown: React.KeyboardEventHandler<HTMLInputElement>
}

export function LogNameFilter(props: Props) {
  const { t } = useTranslation()
  const { isAdminView } = useLogsViewScope()
  const { sensitiveVisible } = useUsageLogsContext()
  const userId = useAuthStore((s) => s.auth.user?.id)
  const [open, setOpen] = useState(false)
  const channel = props.field === 'channel'
  const term = channel ? '' : (props.value?.trim() ?? '')
  const q = useDebounce(term, 300)
  const start = Math.floor((props.range.startTime?.getTime() ?? 0) / 1000)
  const end = Math.floor((props.range.endTime?.getTime() ?? 0) / 1000)
  const path = props.task ? '/api/task' : '/api/log'
  const url = `${path}${isAdminView ? '' : '/self'}/suggestions`
  const params = {
    field: props.field,
    start_timestamp: start,
    end_timestamp: end,
    q,
  }
  const query = useQuery({
    queryKey: ['log-suggestions', userId, url, params],
    enabled:
      (open || (channel && !!props.value)) &&
      (!channel || isAdminView) &&
      q === term &&
      start > 0 &&
      end >= start,
    queryFn: async ({ signal }) => {
      const res = await api.get<{
        success: boolean
        data: (string | { id: number; name: string })[]
      }>(url, {
        params,
        signal,
      })
      const values = requireServerSuccess(res.data).data
      if (!Array.isArray(values)) throw new Error('Failed to query logs')
      return values.map((value) =>
        typeof value === 'string'
          ? { value, label: value }
          : {
              value: String(value.id),
              label: value.name ? `${value.name} #${value.id}` : `#${value.id}`,
            }
      )
    },
    retry: false,
    staleTime: 30000,
    gcTime: 60000,
    meta: { errorToast: false },
  })
  const label = {
    username: t('Username'),
    model_name: props.task ? t('Request Model') : t('Model Name'),
    token_name: t('Token Name'),
    channel: t('Channel'),
  }[props.field]
  const mask =
    props.field !== 'model_name' && !sensitiveVisible
      ? '[-webkit-text-security:disc]'
      : ''
  const names = q === term ? (query.data ?? []) : []
  let empty = t('No results found')
  if (query.isError) empty = t('Loading failed')
  if (query.isFetching || q !== term) empty = t('Loading')
  return (
    <ComboboxInput
      aria-label={label}
      placeholder={label}
      allowCustomValue={channel ? (value) => /^\d*$/.test(value) : true}
      submitCustomValue
      className={`h-8 min-w-0 text-sm leading-5 ${mask}`}
      popupClassName={mask}
      onOpenChange={setOpen}
      options={names}
      emptyText={empty}
      value={props.value ?? ''}
      onValueChange={props.onChange}
      onKeyDown={props.onKeyDown}
    />
  )
}
