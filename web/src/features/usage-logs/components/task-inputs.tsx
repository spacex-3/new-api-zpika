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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

import { getTaskInputs } from '../api'
import { TaskArtifactCard } from './task-artifacts'

function TaskReference(props: {
  url: string
  type: 'image' | 'video'
  index: number
}) {
  const { t } = useTranslation()
  const [preview, setPreview] = useState(false)
  // Only absolute web URLs may be navigated to or previewed, even if an older
  // server returns malformed input. Do not turn data/file/javascript into links.
  try {
    const url = new URL(props.url)
    if (
      !['http:', 'https:'].includes(url.protocol) ||
      url.username ||
      url.password
    ) {
      return null
    }
  } catch {
    return null
  }
  return (
    <div className='min-w-0 space-y-2'>
      <div className='flex min-w-0 items-center gap-2'>
        <a
          href={props.url}
          target='_blank'
          rel='noopener noreferrer'
          className='min-w-0 flex-1 text-xs break-all underline'
        >
          {props.url}
        </a>
        <CopyButton value={props.url} size='sm' />
        <Button
          size='sm'
          variant='outline'
          onClick={() => setPreview(!preview)}
          aria-expanded={preview}
        >
          {preview ? t('Hide preview') : t('Preview')}
        </Button>
      </div>
      {preview ? (
        <TaskArtifactCard
          artifact={{
            key: String(props.index + 1),
            type: props.type,
            content_url: props.url,
          }}
          downloadUrl={props.url}
        />
      ) : null}
    </div>
  )
}

export function TaskInputs(props: { taskId: string }) {
  const { t } = useTranslation()
  const userId = useAuthStore((state) => state.auth.user?.id)
  const query = useQuery({
    queryKey: ['usage-logs', 'task-inputs', userId, props.taskId],
    queryFn: async () => {
      const response = requireServerSuccess(await getTaskInputs(props.taskId))
      if (!response.data) throw new Error('Failed to load task inputs')
      return response.data
    },
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
    meta: { errorToast: false },
  })
  if (query.isPending) return <LoadingState size='sm' className='min-h-20' />
  if (query.isError) {
    return (
      <ErrorState
        title={t('Failed to load task inputs')}
        className='min-h-20'
        onRetry={() => void query.refetch()}
      />
    )
  }
  const input = query.data
  return (
    <div className='min-w-0 space-y-3'>
      <p className='text-muted-foreground text-xs'>
        {input?.retention_days
          ? t(
              'New task input records are kept for {{days}} days and then automatically deleted. Reference links may expire earlier.',
              { days: input.retention_days }
            )
          : t(
              'Only inputs already saved in this task are shown. Missing inputs cannot be recovered; reference links may expire.'
            )}
      </p>
      {input?.limited ? (
        <p className='text-muted-foreground text-xs'>
          {t(
            'Only text and web links are retained. Uploaded files, Base64 media and oversized input may be omitted.'
          )}
        </p>
      ) : null}
      <section aria-label={t('Prompt')} className='min-w-0 space-y-1'>
        <div className='flex items-center justify-between text-xs font-medium'>
          {t('Prompt')}
          {input?.prompt ? <CopyButton value={input.prompt} size='sm' /> : null}
        </div>
        <p className='max-h-56 overflow-auto text-xs break-all whitespace-pre-wrap'>
          {input?.prompt || t('Not recorded')}
        </p>
      </section>
      <section aria-label={t('Reference images')} className='space-y-2'>
        <p className='text-xs font-medium'>{t('Reference images')}</p>
        {input?.images?.length ? (
          input.images.map((url, index) => (
            <TaskReference key={url} url={url} type='image' index={index} />
          ))
        ) : (
          <p className='text-muted-foreground text-xs'>{t('Not recorded')}</p>
        )}
      </section>
      <section aria-label={t('Reference videos')} className='space-y-2'>
        <p className='text-xs font-medium'>{t('Reference videos')}</p>
        {input?.videos?.length ? (
          input.videos.map((url, index) => (
            <TaskReference key={url} url={url} type='video' index={index} />
          ))
        ) : (
          <p className='text-muted-foreground text-xs'>{t('Not recorded')}</p>
        )}
      </section>
    </div>
  )
}
