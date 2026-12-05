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
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import {
  Field,
  FieldGroup,
  FieldLabel,
  FieldError,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'

import {
  actUserMail,
  prepareUserMail,
  type MailAudience,
  type MailJob,
} from '../bulk-api'
import { UserMailJobs } from './user-mail-jobs'

const mailSchema = z.object({
  subject: z.string().trim().min(1).max(200),
  body: z.string().trim().min(1).max(32768),
})
type MailForm = z.infer<typeof mailSchema>

export function UserMailDialog(props: {
  audience: MailAudience
  onClose: () => void
}) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const [preview, setPreview] = useState<MailJob | null>(null)
  const [history, setHistory] = useState(false)
  const [confirm, setConfirm] = useState(false)
  const form = useForm<MailForm>({
    resolver: zodResolver(mailSchema),
    defaultValues: { subject: '', body: '' },
  })
  const prepare = useMutation({
    mutationFn: (values: MailForm) =>
      prepareUserMail(props.audience, values.subject, values.body),
    onSuccess: setPreview,
  })
  const action = useMutation({
    mutationFn: (value: { id: string; action: string }) =>
      actUserMail(value.id, value.action),
    onSuccess: (_, variables) => {
      void client.invalidateQueries({ queryKey: ['user-mail-jobs'] })
      if (variables.action === 'send') {
        setConfirm(false)
        setPreview(null)
        setHistory(true)
      }
      if (variables.action === 'delete') setPreview(null)
    },
  })
  const busy = prepare.isPending || action.isPending
  let audienceLabel = t('All users')
  if (props.audience.mode === 'filtered') {
    audienceLabel = t('All matching users')
  }
  if (props.audience.mode === 'selected') {
    audienceLabel = t('Selected users: {{count}}', {
      count: props.audience.ids?.length ?? 0,
    })
  }
  return (
    <>
      <Dialog
        open
        onOpenChange={(open) => {
          if (!open && !busy) props.onClose()
        }}
        title={t('Email notification')}
        description={audienceLabel}
      >
        <div className='space-y-4'>
          <Button
            variant='outline'
            size='sm'
            onClick={() => setHistory(!history)}
          >
            {history ? t('Compose email') : t('Email jobs')}
          </Button>
          {history && <UserMailJobs />}
          {!history && preview && (
            <section className='space-y-3' aria-label={t('Preview')}>
              <p className='font-medium break-all'>{preview.subject}</p>
              <p className='max-h-72 overflow-auto text-sm break-all whitespace-pre-wrap'>
                {preview.body}
              </p>
              <p>
                {t('Recipients: {{count}}; skipped: {{skipped}}', {
                  count: preview.counts.total,
                  skipped: preview.skipped,
                })}
              </p>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Recipients are fixed for this preview. It expires after 15 minutes. Messages are sent individually in the background.'
                )}
              </p>
              <div className='flex flex-wrap gap-2'>
                <Button disabled={busy} onClick={() => setConfirm(true)}>
                  {t('Send notification')}
                </Button>
                <Button
                  variant='outline'
                  disabled={busy}
                  onClick={() =>
                    action.mutate({ id: preview.id, action: 'test' })
                  }
                >
                  {t('Send test to my email')}
                </Button>
                <Button
                  variant='outline'
                  disabled={busy}
                  onClick={() =>
                    action.mutate({ id: preview.id, action: 'delete' })
                  }
                >
                  {t('Edit')}
                </Button>
              </div>
              {action.isSuccess && (
                <p role='status'>{t('Operation completed')}</p>
              )}
            </section>
          )}
          {!history && !preview && (
            <form
              onSubmit={form.handleSubmit((values) => prepare.mutate(values))}
              className='space-y-4'
            >
              <FieldGroup>
                <Field data-invalid={!!form.formState.errors.subject}>
                  <FieldLabel htmlFor='user-mail-subject'>
                    {t('Subject')}
                  </FieldLabel>
                  <Input
                    id='user-mail-subject'
                    maxLength={200}
                    aria-invalid={!!form.formState.errors.subject}
                    {...form.register('subject')}
                  />
                  {form.formState.errors.subject && (
                    <FieldError>{t('Invalid parameters')}</FieldError>
                  )}
                </Field>
                <Field data-invalid={!!form.formState.errors.body}>
                  <FieldLabel htmlFor='user-mail-body'>
                    {t('Content')}
                  </FieldLabel>
                  <Textarea
                    id='user-mail-body'
                    rows={8}
                    maxLength={32768}
                    aria-invalid={!!form.formState.errors.body}
                    {...form.register('body')}
                  />
                  {form.formState.errors.body && (
                    <FieldError>{t('Invalid parameters')}</FieldError>
                  )}
                </Field>
              </FieldGroup>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Plain text and links are supported. Users without valid email addresses are skipped; duplicate addresses receive one message.'
                )}
              </p>
              <Button type='submit' disabled={busy}>
                {t('Preview recipients')}
              </Button>
            </form>
          )}
        </div>
      </Dialog>
      <ConfirmDialog
        open={confirm}
        onOpenChange={setConfirm}
        title={t('Send notification')}
        desc={t(
          'Send this email to {{count}} recipients? Sent messages cannot be recalled.',
          { count: preview?.counts.total ?? 0 }
        )}
        isLoading={action.isPending}
        handleConfirm={() => {
          if (preview) action.mutate({ id: preview.id, action: 'send' })
        }}
      />
    </>
  )
}
