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
import { useState } from 'react'
import { useForm, useFormContext, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { FieldGroup, FieldSet, FieldLegend } from '@/components/ui/field'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'

import {
  SettingsForm,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'
import {
  barkDefaultTemplates,
  barkFieldLabels,
  barkFields,
  barkPreview,
  createBarkSchema,
  parseBarkSettings,
  type BarkEvent,
  type BarkSettings,
} from './bark-settings-schema'

function BarkEventEditor(props: { event: BarkEvent; busy: boolean }) {
  const { t } = useTranslation()
  const form = useFormContext<BarkSettings>()
  const value = useWatch({ control: form.control, name: props.event })
  const [target, setTarget] = useState<'title' | 'body'>('body')
  const labels = barkFieldLabels(t)
  const defaults = barkDefaultTemplates(props.event, t)
  const title =
    props.event === 'recharge'
      ? t('Recharge received')
      : t('Frequent channel errors')

  return (
    <FieldSet>
      <FieldLegend>{title}</FieldLegend>
      <FormField
        control={form.control}
        name={`${props.event}.enabled`}
        render={({ field }) => (
          <SettingsSwitchItem>
            <SettingsSwitchContent>
              <FormLabel>{title}</FormLabel>
            </SettingsSwitchContent>
            <FormControl>
              <Switch
                checked={field.value}
                onCheckedChange={field.onChange}
                disabled={props.busy}
              />
            </FormControl>
          </SettingsSwitchItem>
        )}
      />
      <FieldGroup>
        <FormField
          control={form.control}
          name={`${props.event}.title`}
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Notification title')}</FormLabel>
              <FormControl>
                <Input
                  {...field}
                  onFocus={() => setTarget('title')}
                  placeholder={defaults.title}
                  disabled={props.busy || !value.enabled}
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        <FormField
          control={form.control}
          name={`${props.event}.body`}
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Notification body')}</FormLabel>
              <FormControl>
                <Textarea
                  {...field}
                  onFocus={() => setTarget('body')}
                  placeholder={defaults.body}
                  rows={7}
                  disabled={props.busy || !value.enabled}
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        <p className='text-muted-foreground text-sm'>
          {t(
            'Leave blank for the default template. Click a field to append it to the last edited title or body.'
          )}
        </p>
        <div className='flex flex-wrap gap-2'>
          {barkFields[props.event].map((field) => (
            <Button
              key={field}
              type='button'
              variant='outline'
              size='sm'
              disabled={props.busy || !value.enabled}
              onClick={() => {
                const path = `${props.event}.${target}` as const
                form.setValue(path, `${form.getValues(path)}{{${field}}}`, {
                  shouldDirty: true,
                  shouldValidate: true,
                })
                form.setFocus(path)
              }}
            >
              {labels[field]} <code>{`{{${field}}}`}</code>
            </Button>
          ))}
        </div>
        <div
          className='bg-muted min-w-0 rounded-lg p-4'
          aria-label={t('Sample preview')}
        >
          <p className='text-muted-foreground mb-2 text-xs'>
            {t('Sample preview')}
          </p>
          <p className='font-medium break-words'>
            {barkPreview(value.title.trim() ? value.title : defaults.title)}
          </p>
          <p className='text-sm break-words whitespace-pre-wrap'>
            {barkPreview(value.body.trim() ? value.body : defaults.body)}
          </p>
        </div>
      </FieldGroup>
    </FieldSet>
  )
}

function BarkSettingsForm(props: { settings: BarkSettings }) {
  const { t } = useTranslation()
  const update = useUpdateOption()
  const form = useForm<BarkSettings>({
    resolver: zodResolver(createBarkSchema(t)),
    defaultValues: props.settings,
  })
  const busy = update.isPending || form.formState.isSubmitting
  const submit = form.handleSubmit(async (values) => {
    try {
      await update.mutateAsync({
        key: 'BarkNotifications',
        value: JSON.stringify(values),
      })
      form.reset(values)
    } catch {
      // useUpdateOption displays the server error; keep the unsaved draft.
    }
  })
  return (
    <Form {...form}>
      <SettingsForm onSubmit={submit}>
        <SettingsPageFormActions
          onSave={submit}
          isSaving={busy}
          isSaveDisabled={!form.formState.isDirty}
        />
        <BarkEventEditor event='recharge' busy={busy} />
        <BarkEventEditor event='channel_error' busy={busy} />
        <Button
          type='button'
          variant='outline'
          disabled={busy}
          onClick={() => {
            for (const event of ['recharge', 'channel_error'] as const) {
              form.setValue(`${event}.title`, '', {
                shouldDirty: true,
                shouldValidate: true,
              })
              form.setValue(`${event}.body`, '', {
                shouldDirty: true,
                shouldValidate: true,
              })
            }
          }}
        >
          {t('Restore default templates')}
        </Button>
      </SettingsForm>
    </Form>
  )
}

export function BarkSettingsSection(props: { value: string }) {
  const { t } = useTranslation()
  const settings = parseBarkSettings(props.value, t)
  return (
    <SettingsSection title={t('Bark notifications')}>
      <p className='text-muted-foreground text-sm'>
        {t(
          'Saved templates apply to subsequent notifications without restarting. Recipients and Bark encryption use the existing settings.'
        )}
      </p>
      <p className='text-muted-foreground text-sm'>
        {t(
          'Daily totals use successful wallet recharges from Beijing midnight, including administrator credits. Other events and error thresholds keep their existing settings.'
        )}
      </p>
      {settings ? (
        <BarkSettingsForm key={props.value} settings={settings} />
      ) : (
        <p role='alert'>{t('Invalid Bark notification settings')}</p>
      )}
    </SettingsSection>
  )
}
