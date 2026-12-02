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
import { useState } from 'react'
import {
  Controller,
  useFieldArray,
  useFormContext,
  useWatch,
} from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Field, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'

import { eventLabels, fieldLabels } from './labels'
import { samplePreview, type RulesForm } from './schema'
import type { CenterState } from './types'

export function RuleFields(props: { index: number; data: CenterState }) {
  const { t } = useTranslation()
  const form = useFormContext<RulesForm>()
  const prefix = `rules.${props.index}` as const
  const rule = useWatch({ control: form.control, name: prefix })
  const conditions = useFieldArray({
    control: form.control,
    name: `${prefix}.conditions`,
  })
  const [insertInto, setInsertInto] = useState<'title' | 'body'>('body')
  const spec = props.data.catalog.find((item) => item.id === rule.event)
  const id = rule.id
  const events = eventLabels(t)
  const labels = fieldLabels(t)
  return (
    <section
      className='space-y-5 rounded-xl border p-5'
      aria-label={t('Notification rule')}
    >
      <div className='grid gap-4 sm:grid-cols-2'>
        <Field>
          <FieldLabel htmlFor={`${id}-name`}>{t('Name')}</FieldLabel>
          <Input
            id={`${id}-name`}
            {...form.register(`${prefix}.name`)}
            maxLength={200}
          />
        </Field>
        <Field>
          <FieldLabel htmlFor={`${id}-enabled`}>{t('Enabled')}</FieldLabel>
          <Controller
            control={form.control}
            name={`${prefix}.enabled`}
            render={({ field }) => (
              <Switch
                id={`${id}-enabled`}
                checked={field.value}
                onCheckedChange={field.onChange}
              />
            )}
          />
        </Field>
        <Field>
          <FieldLabel htmlFor={`${id}-event`}>{t('Event type')}</FieldLabel>
          <NativeSelect
            id={`${id}-event`}
            {...form.register(`${prefix}.event`, {
              onChange: () => {
                form.setValue(`${prefix}.conditions`, [])
                form.setValue(`${prefix}.title`, '')
                form.setValue(`${prefix}.body`, '')
              },
            })}
          >
            {props.data.catalog.map((event) => (
              <NativeSelectOption key={event.id} value={event.id}>
                {events[event.id] ?? event.id}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </Field>
        <Field>
          <FieldLabel htmlFor={`${id}-target`}>{t('Recipient')}</FieldLabel>
          <NativeSelect
            id={`${id}-target`}
            {...form.register(`${prefix}.target`)}
          >
            <NativeSelectOption value=''>{t('Select')}</NativeSelectOption>
            {props.data.recipients.map((target) => (
              <NativeSelectOption key={target.id} value={target.id}>
                {target.name}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </Field>
        <Field>
          <FieldLabel htmlFor={`${id}-ids`}>
            {t('Entity IDs (comma-separated)')}
          </FieldLabel>
          <Input
            id={`${id}-ids`}
            {...form.register(`${prefix}.entity_ids`)}
            placeholder='115,116'
          />
          <p className='text-muted-foreground text-xs'>
            {t(
              'Blank means all entities. Low balance requires explicit user IDs.'
            )}
          </p>
        </Field>
        <Field>
          <FieldLabel htmlFor={`${id}-cooldown`}>
            {t('Cooldown (seconds)')}
          </FieldLabel>
          <Input
            id={`${id}-cooldown`}
            type='number'
            min={0}
            max={86400}
            {...form.register(`${prefix}.cooldown`, { valueAsNumber: true })}
          />
        </Field>
        {rule.event === 'channel.errors' && (
          <Field>
            <FieldLabel htmlFor={`${id}-window`}>
              {t('Rolling window (seconds)')}
            </FieldLabel>
            <Input
              id={`${id}-window`}
              type='number'
              min={10}
              max={3600}
              {...form.register(`${prefix}.window`, { valueAsNumber: true })}
            />
          </Field>
        )}
        {(rule.event === 'channel.errors' || rule.event === 'balance.low') && (
          <Field>
            <FieldLabel htmlFor={`${id}-threshold`}>
              {rule.event === 'channel.errors'
                ? t('Notify at error count')
                : t('Balance threshold (USD)')}
            </FieldLabel>
            <Input
              id={`${id}-threshold`}
              type='number'
              min={0}
              step='any'
              {...form.register(`${prefix}.threshold`, { valueAsNumber: true })}
            />
          </Field>
        )}
      </div>
      <fieldset className='space-y-3'>
        <legend className='mb-2 text-sm font-medium'>
          {t('Conditions (all must match)')}
        </legend>
        {conditions.fields.map((condition, index) => (
          <div key={condition.id} className='flex flex-wrap items-center gap-2'>
            <NativeSelect
              aria-label={t('Condition field')}
              {...form.register(`${prefix}.conditions.${index}.field`)}
            >
              {spec?.fields.map((field) => (
                <NativeSelectOption key={field} value={field}>
                  {labels[field] ?? field}
                </NativeSelectOption>
              ))}
            </NativeSelect>
            <NativeSelect
              aria-label={t('Operator')}
              {...form.register(`${prefix}.conditions.${index}.op`)}
            >
              {[
                ['eq', '='],
                ['ne', '≠'],
                ['gte', '≥'],
                ['lte', '≤'],
                ['contains', t('Contains')],
              ].map(([value, label]) => (
                <NativeSelectOption key={value} value={value}>
                  {label}
                </NativeSelectOption>
              ))}
            </NativeSelect>
            <Input
              className='w-40'
              aria-label={t('Condition value')}
              {...form.register(`${prefix}.conditions.${index}.value`)}
            />
            <Button
              type='button'
              variant='outline'
              onClick={() => conditions.remove(index)}
            >
              {t('Remove')}
            </Button>
          </div>
        ))}
        <Button
          type='button'
          variant='outline'
          disabled={conditions.fields.length >= 8}
          onClick={() =>
            conditions.append({
              field: spec?.fields[0] ?? '',
              op: 'eq',
              value: '',
            })
          }
        >
          {t('Add condition')}
        </Button>
      </fieldset>
      <Field>
        <FieldLabel htmlFor={`${id}-title`}>
          {t('Notification title')}
        </FieldLabel>
        <Input
          id={`${id}-title`}
          maxLength={512}
          {...form.register(`${prefix}.title`)}
          onFocus={() => setInsertInto('title')}
        />
      </Field>
      <Field>
        <FieldLabel htmlFor={`${id}-body`}>{t('Notification body')}</FieldLabel>
        <Textarea
          id={`${id}-body`}
          rows={5}
          maxLength={8192}
          {...form.register(`${prefix}.body`)}
          onFocus={() => setInsertInto('body')}
        />
      </Field>
      <div className='space-y-2'>
        <p className='text-muted-foreground text-sm'>
          {t('Insert a field. Blank templates use all available fields.')}
        </p>
        <div className='flex flex-wrap gap-2'>
          {spec?.fields.map((field) => (
            <Button
              type='button'
              size='sm'
              variant='outline'
              className='h-auto max-w-full text-left break-all whitespace-normal'
              key={field}
              onClick={() =>
                form.setValue(
                  `${prefix}.${insertInto}`,
                  `${form.getValues(`${prefix}.${insertInto}`)}{{${field}}}`,
                  { shouldDirty: true }
                )
              }
            >{`${labels[field] ?? field} {{${field}}}`}</Button>
          ))}
        </div>
      </div>
      <div
        aria-label={t('Sample preview')}
        className='bg-muted space-y-2 rounded-lg p-4 text-sm'
      >
        <p className='font-medium'>{t('Sample preview')}</p>
        <p className='font-medium break-words'>{samplePreview(rule.title)}</p>
        <p className='break-words whitespace-pre-wrap'>
          {samplePreview(rule.body)}
        </p>
      </div>
    </section>
  )
}
