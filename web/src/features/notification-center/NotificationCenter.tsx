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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Field, FieldError, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import { RulesEditor } from './RulesEditor'
import { loginSchema } from './schema'
import { centerRequest, type CenterState } from './types'

function Login(props: { onLogin: () => void }) {
  const { t } = useTranslation()
  const form = useForm({
    resolver: zodResolver(loginSchema),
    defaultValues: { token: '' },
  })
  const login = useMutation({
    mutationFn: (token: string) => centerRequest('login', {}, 'POST', token),
    onSuccess: () => {
      form.reset()
      props.onLogin()
    },
  })
  return (
    <form
      className='mx-auto max-w-md space-y-4 rounded-xl border p-6'
      onSubmit={form.handleSubmit((values) => login.mutate(values.token))}
    >
      <Field>
        <FieldLabel htmlFor='admin-token'>
          {t('Sidecar administrator token')}
        </FieldLabel>
        <Input
          id='admin-token'
          type='password'
          autoComplete='current-password'
          {...form.register('token')}
        />
      </Field>
      {form.formState.errors.token && (
        <FieldError>{t('Enter a token of 32 to 256 characters.')}</FieldError>
      )}
      {login.error && <FieldError>{t(login.error.message)}</FieldError>}
      <Button type='submit' disabled={login.isPending}>
        {t('Sign In')}
      </Button>
    </form>
  )
}

function Activity(props: { data: CenterState }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const client = useQueryClient()
  const [target, setTarget] = useState(props.data.recipients[0]?.id ?? '')
  const send = useMutation({
    mutationFn: () => centerRequest('test', { target }),
    onSuccess: () =>
      client.invalidateQueries({ queryKey: ['notification-center'] }),
  })
  const retry = useMutation({
    mutationFn: (id: string) => centerRequest('retry', { id }),
    onSuccess: () =>
      client.invalidateQueries({ queryKey: ['notification-center'] }),
  })
  const statusKeys: Record<string, string> = {
    pending: 'Pending',
    sent: 'Sent',
    failed: 'Failed',
    suppressed: 'Cooldown active',
    filtered: 'Conditions did not match',
    cancelled: 'Cancelled',
  }
  return (
    <div className='space-y-6'>
      <section className='space-y-3 rounded-xl border p-5'>
        <h2 className='font-semibold'>{t('Source status')}</h2>
        <p className='text-muted-foreground text-sm'>
          {t('Polling interval: {{seconds}} seconds', {
            seconds: formatNumber(props.data.poll_seconds, locale),
          })}
        </p>
        {!Object.keys(props.data.sources).length && (
          <p>{t('No active sources')}</p>
        )}
        {Object.entries(props.data.sources).map(([source, status]) => (
          <div key={source} className='flex flex-wrap gap-3 text-sm'>
            <code>{source}</code>
            <span>
              {status.last_success
                ? new Date(status.last_success * 1000).toLocaleString(locale)
                : '—'}
            </span>
            <span
              className={
                status.error ? 'text-destructive' : 'text-muted-foreground'
              }
            >
              {status.error
                ? t('Source unavailable; progress retained')
                : t('Healthy')}
            </span>
            {status.error && (
              <code className='break-words'>{status.error}</code>
            )}
          </div>
        ))}
        <div className='flex flex-wrap gap-3'>
          <NativeSelect
            aria-label={t('Test recipient')}
            value={target}
            onChange={(event) => setTarget(event.target.value)}
          >
            {props.data.recipients.map((recipient) => (
              <NativeSelectOption key={recipient.id} value={recipient.id}>
                {recipient.name}
              </NativeSelectOption>
            ))}
          </NativeSelect>
          <Button
            variant='outline'
            disabled={!target || send.isPending}
            onClick={() => send.mutate()}
          >
            {t('Send test notification')}
          </Button>
        </div>
        {send.error && <FieldError>{t(send.error.message)}</FieldError>}
        {send.isSuccess && <p role='status'>{t('Test notification queued')}</p>}
      </section>
      <section className='space-y-3'>
        <h2 className='font-semibold'>{t('Delivery history')}</h2>
        {retry.error && <FieldError>{t(retry.error.message)}</FieldError>}
        {!props.data.deliveries.length && (
          <EmptyState title={t('No notifications yet')} />
        )}
        <div className='max-h-[32rem] space-y-2 overflow-y-auto'>
          {[...props.data.deliveries].reverse().map((delivery) => (
            <details
              key={delivery.id}
              className='rounded-lg border p-3 text-sm'
            >
              <summary className='cursor-pointer break-words'>
                {new Date(delivery.created_at * 1000).toLocaleString(locale)} ·{' '}
                {delivery.rule_name} ·{' '}
                {t(statusKeys[delivery.status] ?? 'Unknown')}
              </summary>
              <div className='mt-3 space-y-2'>
                <p className='font-medium'>{delivery.title}</p>
                <p className='break-words whitespace-pre-wrap'>
                  {delivery.body}
                </p>
                <p>
                  {t('Attempts')}: {formatNumber(delivery.attempts, locale)}
                </p>
                {delivery.reason && <p>{t(delivery.reason)}</p>}
                {delivery.status === 'failed' && (
                  <Button
                    variant='outline'
                    size='sm'
                    disabled={retry.isPending}
                    onClick={() => retry.mutate(delivery.id)}
                  >
                    {t('Retry')}
                  </Button>
                )}
              </div>
            </details>
          ))}
        </div>
      </section>
    </div>
  )
}

export function NotificationCenter() {
  const { t, i18n } = useTranslation()
  const [authenticated, setAuthenticated] = useState(false)
  const client = useQueryClient()
  const state = useQuery({
    queryKey: ['notification-center'],
    queryFn: () => centerRequest<CenterState>('state'),
    enabled: authenticated,
    refetchInterval: 30000,
    refetchIntervalInBackground: false,
  })
  const logout = useMutation({
    mutationFn: () => centerRequest('logout', {}),
    onSuccess: () => {
      setAuthenticated(false)
      client.removeQueries({ queryKey: ['notification-center'] })
    },
  })
  return (
    <main className='mx-auto max-w-6xl space-y-7 px-4 py-8 sm:px-8'>
      <header className='flex flex-wrap items-center gap-4'>
        <h1 className='mr-auto text-2xl font-semibold'>
          new-api · {t('Bark notification center')}
        </h1>
        <NativeSelect
          aria-label={t('Language')}
          value={i18n.language}
          onChange={(event) => void i18n.changeLanguage(event.target.value)}
        >
          {[
            ['en', 'English'],
            ['zhCN', '简体中文'],
            ['zhTW', '繁體中文'],
            ['fr', 'Français'],
            ['ja', '日本語'],
            ['ru', 'Русский'],
            ['vi', 'Tiếng Việt'],
          ].map(([value, label]) => (
            <NativeSelectOption value={value} key={value}>
              {label}
            </NativeSelectOption>
          ))}
        </NativeSelect>
        {authenticated && (
          <Button
            variant='outline'
            disabled={logout.isPending}
            onClick={() => logout.mutate()}
          >
            {t('Sign Out')}
          </Button>
        )}
      </header>
      <div className='bg-muted space-y-2 rounded-xl p-4 text-sm'>
        <p>
          {t(
            'Independent read-only observer. Rules and delivery records stay outside new-api.'
          )}
        </p>
        <p>
          {t(
            'Polling may miss brief changes without audit records. First activation skips history. Existing Bark notifications remain independent.'
          )}
        </p>
        <p>
          {t(
            'RMB totals cover Epay and administrator credits. Balances are observed values; daily totals use Beijing time.'
          )}
        </p>
      </div>
      {logout.error && <FieldError>{t(logout.error.message)}</FieldError>}
      {!authenticated && <Login onLogin={() => setAuthenticated(true)} />}
      {authenticated && state.isPending && <LoadingState />}
      {authenticated && state.error && (
        <ErrorState
          description={t(state.error.message)}
          onRetry={() => void state.refetch()}
          action={
            <Button
              variant='outline'
              onClick={() => {
                setAuthenticated(false)
                client.removeQueries({ queryKey: ['notification-center'] })
              }}
            >
              {t('Sign In')}
            </Button>
          }
        />
      )}
      {authenticated && state.data && (
        <>
          <RulesEditor data={state.data} />
          <Activity data={state.data} />
        </>
      )}
    </main>
  )
}
