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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, ChevronLeft, ChevronRight } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { api } from '@/lib/api'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

import { AnnouncementDetailModal } from './announcement-detail-dialog'

type Entry = {
  key: string
  item: { content: string; publishDate: string; extra?: string }
}
type Inbox = { success: boolean; data: Entry[] }

export function UnreadAnnouncements({ userId }: { userId: number }) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const [dismissed, setDismissed] = useState(false)
  const [index, setIndex] = useState(0)
  const queryKey = ['overview-announcements', userId]
  const inbox = useQuery({
    queryKey,
    queryFn: async ({ signal }) => {
      const res = await api.get<Inbox>('/api/user/announcements/unread', {
        signal,
      })
      return requireServerSuccess(res.data).data
    },
    enabled: !dismissed,
    refetchOnMount: 'always',
    refetchOnWindowFocus: false,
    gcTime: 0,
    retry: false,
    meta: { errorToast: false },
  })
  const read = useMutation({
    mutationFn: async (key: string) => {
      const res = await api.post<Inbox>('/api/user/announcements/read', { key })
      return requireServerSuccess(res.data).data
    },
    onSuccess: (remaining) => {
      client.setQueryData(queryKey, remaining)
      setIndex(Math.max(0, Math.min(index, remaining.length - 1)))
    },
    onError: (error) =>
      handleServerError(error, t('Failed to mark announcement as read')),
  })
  const entries = inbox.data ?? []
  const position = Math.min(index, entries.length - 1)
  const current = entries[position]
  if (dismissed || !current || !inbox.isFetchedAfterMount) return null
  return (
    <AnnouncementDetailModal
      open
      onOpenChange={(open) => {
        if (!open) setDismissed(true)
      }}
      announcement={current.item}
      itemKey={current.key}
      title={
        <span className='flex items-baseline gap-3'>
          {t('Announcements')}
          <span className='text-muted-foreground text-sm font-normal tabular-nums'>
            {position + 1} / {entries.length}
          </span>
        </span>
      }
      footer={
        <div className='flex w-full flex-wrap items-center justify-between gap-2'>
          <div className='flex items-center gap-1'>
            <Button
              size='sm'
              variant='ghost'
              disabled={read.isPending || position === 0}
              onClick={() => setIndex(position - 1)}
            >
              <ChevronLeft aria-hidden />
              {t('Previous announcement')}
            </Button>
            <Button
              size='sm'
              variant='ghost'
              disabled={read.isPending || position === entries.length - 1}
              onClick={() => setIndex(position + 1)}
            >
              {t('Next announcement')}
              <ChevronRight aria-hidden />
            </Button>
          </div>
          <Button
            size='sm'
            disabled={read.isPending}
            onClick={() => read.mutate(current.key)}
          >
            <Check aria-hidden />
            {t('Mark as read')}
          </Button>
        </div>
      }
    />
  )
}
