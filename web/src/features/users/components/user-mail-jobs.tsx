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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'

import { actUserMail, listUserMail } from '../bulk-api'

export function UserMailJobs() {
  const { t } = useTranslation()
  const client = useQueryClient()
  const [action, setAction] = useState<{ id: string; action: string } | null>(
    null
  )
  const jobs = useQuery({
    queryKey: ['user-mail-jobs'],
    queryFn: listUserMail,
    refetchInterval: 5000,
  })
  const mutation = useMutation({
    mutationFn: (value: { id: string; action: string }) =>
      actUserMail(value.id, value.action),
    onSuccess: () => {
      setAction(null)
      void client.invalidateQueries({ queryKey: ['user-mail-jobs'] })
    },
  })
  if (jobs.isError) {
    return (
      <ErrorState
        onRetry={() => {
          void jobs.refetch()
        }}
      />
    )
  }
  if (jobs.isPending) return <p role='status'>{t('Loading...')}</p>
  if (!jobs.data.length) return <EmptyState title={t('No email jobs')} />
  return (
    <div className='space-y-4'>
      <p className='text-muted-foreground text-xs'>
        {t(
          'Accepted means the mail provider accepted the message, not confirmed delivery. Uncertain messages are not retried. Only your jobs are shown; up to 100 recipient issues per job.'
        )}
      </p>
      {jobs.data.map((job) => (
        <section
          key={job.id}
          className='space-y-2 rounded-md border p-3'
          aria-label={job.subject}
        >
          <p className='font-medium break-all'>{job.subject}</p>
          <Badge variant='secondary'>{t(mailStatusLabel(job.status))}</Badge>
          <div className='flex flex-wrap gap-3 text-xs'>
            {Object.entries(job.counts).map(([status, count]) => (
              <span key={status}>
                {t(mailStatusLabel(status))}: {count}
              </span>
            ))}
            <span>
              {t('Skipped')}: {job.skipped}
            </span>
          </div>
          <div className='flex flex-wrap gap-2'>
            {(job.status === 'queued' || job.status === 'draft') && (
              <Button
                size='sm'
                variant='outline'
                disabled={mutation.isPending}
                onClick={() => setAction({ id: job.id, action: 'cancel' })}
              >
                {t('Cancel')}
              </Button>
            )}
            {job.status === 'completed' && job.counts.failed > 0 && (
              <Button
                size='sm'
                variant='outline'
                disabled={mutation.isPending}
                onClick={() => setAction({ id: job.id, action: 'retry' })}
              >
                {t('Retry failed recipients')}
              </Button>
            )}
            {job.status !== 'queued' && !job.counts.sending && (
              <Button
                size='sm'
                variant='outline'
                disabled={mutation.isPending}
                onClick={() => setAction({ id: job.id, action: 'delete' })}
              >
                {t('Delete')}
              </Button>
            )}
          </div>
          {job.recipients.length > 0 && (
            <details className='text-xs'>
              <summary className='cursor-pointer'>{t('Details')}</summary>
              <div className='max-h-48 overflow-auto'>
                {job.recipients.map((recipient) => (
                  <p className='break-all' key={recipient.id}>
                    #{recipient.id} {recipient.email}:{' '}
                    {t(mailStatusLabel(recipient.status))} —{' '}
                    {t(recipient.reason ?? '')}
                  </p>
                ))}
              </div>
            </details>
          )}
        </section>
      ))}
      <ConfirmDialog
        open={!!action}
        onOpenChange={(open) => {
          if (!open) setAction(null)
        }}
        title={t('Confirm operation')}
        desc={t(
          'Cancel stops pending messages only. Retrying sends only definite failures; accepted and uncertain messages are excluded.'
        )}
        isLoading={mutation.isPending}
        handleConfirm={() => {
          if (action) mutation.mutate(action)
        }}
      />
    </div>
  )
}
function mailStatusLabel(status: string): string {
  const labels: Record<string, string> = {
    draft: 'Draft',
    queued: 'Queued',
    completed: 'Completed',
    cancelled: 'Cancelled',
    pending: 'Pending',
    sending: 'Sending',
    accepted: 'Accepted by mail provider',
    failed: 'Failed',
    uncertain: 'Delivery uncertain',
    skipped: 'Skipped',
    total: 'Total',
  }
  return labels[status] ?? status
}
