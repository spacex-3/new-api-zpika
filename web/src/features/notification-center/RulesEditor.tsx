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
import { useRef, useState } from 'react'
import { FormProvider, useFieldArray, useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { EmptyState } from '@/components/empty-state'
import { Button } from '@/components/ui/button'
import { FieldError } from '@/components/ui/field'

import { RuleFields } from './RuleFields'
import { formRules, newRule, rulesSchema, type RulesForm } from './schema'
import { centerRequest, type CenterState, type Rule } from './types'

export function RulesEditor(props: { data: CenterState }) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const form = useForm<RulesForm>({
    resolver: zodResolver(rulesSchema),
    defaultValues: formRules(props.data.rules ?? []),
  })
  const rules = useFieldArray({
    control: form.control,
    name: 'rules',
    keyName: 'formKey',
  })
  const [selected, setSelected] = useState(0)
  const [confirm, setConfirm] = useState<'remove' | 'reload' | null>(null)
  const version = useRef(props.data.rules_version)
  const save = useMutation({
    mutationFn: async (values: RulesForm) => {
      const payload: Rule[] = values.rules.map((rule) => ({
        ...rule,
        entity_ids: rule.entity_ids.trim()
          ? rule.entity_ids.split(',').map(Number)
          : [],
      }))
      await centerRequest(
        'rules',
        { version: version.current, rules: payload },
        'PUT'
      )
      return centerRequest<CenterState>('state')
    },
    onSuccess: (data) => {
      version.current = data.rules_version
      form.reset(formRules(data.rules))
      client.setQueryData(['notification-center'], data)
    },
  })
  return (
    <FormProvider {...form}>
      <form
        onSubmit={form.handleSubmit((values) => save.mutate(values))}
        className='space-y-4'
      >
        <div className='flex flex-wrap items-center gap-3'>
          <h2 className='mr-auto text-lg font-semibold'>
            {t('Notification rules')}
          </h2>
          <Button
            type='button'
            variant='outline'
            disabled={
              rules.fields.length >= 50 ||
              save.isPending ||
              !props.data.recipients.length
            }
            onClick={() => {
              rules.append(newRule(props.data))
              setSelected(rules.fields.length)
            }}
          >
            {t('Add rule')}
          </Button>
          <Button
            type='button'
            variant='outline'
            disabled={save.isPending}
            onClick={() => setConfirm('reload')}
          >
            {t('Reload')}
          </Button>
          <Button type='submit' disabled={save.isPending}>
            {t('Save Changes')}
          </Button>
        </div>
        {!props.data.recipients.length && (
          <p role='status'>
            {t('Configure a Bark recipient on the sidecar server first.')}
          </p>
        )}
        <p className='text-muted-foreground text-sm'>
          {t(
            'New rules start disabled. Saving rules never changes new-api settings.'
          )}
        </p>
        {Object.keys(form.formState.errors).length > 0 && (
          <FieldError>
            {t('Check rule names, recipients, IDs and numeric limits.')}
          </FieldError>
        )}
        {save.error && <FieldError>{t(save.error.message)}</FieldError>}
        {save.isSuccess && !form.formState.isDirty && (
          <p role='status'>{t('Saved successfully')}</p>
        )}
        {!rules.fields.length ? (
          <EmptyState title={t('No notification rules')} />
        ) : (
          <div className='grid items-start gap-4 md:grid-cols-[220px_minmax(0,1fr)]'>
            <nav
              aria-label={t('Notification rules')}
              className='flex flex-col gap-2'
            >
              {rules.fields.map((rule, index) => (
                <Button
                  type='button'
                  key={rule.formKey}
                  variant={index === selected ? 'secondary' : 'ghost'}
                  className='justify-start overflow-hidden'
                  aria-pressed={index === selected}
                  onClick={() => setSelected(index)}
                >
                  {form.watch(`rules.${index}.name`) || t('Untitled rule')}
                </Button>
              ))}
            </nav>
            <div className='min-w-0 space-y-3'>
              {rules.fields[selected] && (
                <RuleFields
                  key={rules.fields[selected].formKey}
                  index={selected}
                  data={props.data}
                />
              )}
              <Button
                type='button'
                variant='outline'
                disabled={save.isPending}
                onClick={() => setConfirm('remove')}
              >
                {t('Delete rule')}
              </Button>
            </div>
          </div>
        )}
        <ConfirmDialog
          open={confirm !== null}
          onOpenChange={(open) => {
            if (!open) setConfirm(null)
          }}
          title={confirm === 'remove' ? t('Delete rule') : t('Reload')}
          desc={t('Unsaved edits may be discarded. Continue?')}
          handleConfirm={() => {
            if (confirm === 'remove') {
              rules.remove(selected)
              setSelected(0)
            } else {
              form.reset(formRules(props.data.rules))
              version.current = props.data.rules_version
              setSelected(0)
              save.reset()
            }
            setConfirm(null)
          }}
        />
      </form>
    </FormProvider>
  )
}
