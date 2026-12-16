import { useQuery } from '@tanstack/react-query'
import { Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { MultiSelect } from '@/components/multi-select'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

type Channel = { id: number; name: string; group: string }
type Rule = { channel_id: number; groups: string[]; all_groups: boolean }

function groups(channel?: Channel) {
  return (
    channel?.group
      .split(',')
      .map((value) => value.trim())
      .filter((value) => value && value !== 'auto') ?? []
  )
}

export function PromptExceptions(props: {
  value: string
  onChange: (value: string) => void
}) {
  const { t } = useTranslation()
  const {
    data: channels = [],
    isLoading,
    isError,
  } = useQuery({
    queryKey: ['channels', 'prompt-exceptions'],
    queryFn: async () => {
      const res = await api.get<{ success: boolean; data: Channel[] }>(
        '/api/option/request_policy/channels'
      )
      return requireServerSuccess(res.data).data
    },
  })
  const rules: Rule[] = JSON.parse(props.value || '[]')
  const byId = new Map(channels.map((channel) => [channel.id, channel]))
  const update = (id: number, rule?: Rule) => {
    props.onChange(
      JSON.stringify(
        rules.flatMap((item) => {
          if (item.channel_id !== id) return [item]
          return rule ? [rule] : []
        })
      )
    )
  }
  const label = (id: number) => `#${id} ${byId.get(id)?.name ?? ''}`.trim()
  return (
    <section className='grid min-w-0 gap-3'>
      <h3 className='text-sm font-medium'>{t('Prompt filter exceptions')}</h3>
      <MultiSelect
        placeholder={t('Channels')}
        disabled={isLoading || isError}
        options={channels
          .filter((channel) => groups(channel).length)
          .map((channel) => ({
            value: String(channel.id),
            label: label(channel.id),
          }))}
        selected={rules.map((rule) => String(rule.channel_id))}
        onChange={(ids) =>
          props.onChange(
            JSON.stringify(
              ids.map(Number).map(
                (id) =>
                  rules.find((rule) => rule.channel_id === id) ?? {
                    channel_id: id,
                    groups: groups(byId.get(id)),
                    all_groups: false,
                  }
              )
            )
          )
        }
        maxVisibleChips={3}
      />
      {isError && <p role='alert'>{t('Loading failed')}</p>}
      {rules.map((rule) => {
        const id = rule.channel_id
        const available = groups(byId.get(id))
        return (
          <div
            role='group'
            aria-label={label(id)}
            key={id}
            className='grid min-w-0 items-center gap-2 border-t pt-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,2fr)_auto_auto]'
          >
            <span className='text-sm wrap-anywhere'>{label(id)}</span>
            <MultiSelect
              disabled={rule.all_groups || !available.length}
              placeholder={t('Groups')}
              options={available.map((value) => ({ value, label: value }))}
              selected={rule.groups ?? []}
              onChange={(values) => {
                if (values.length) update(id, { ...rule, groups: values })
              }}
            />
            <label className='flex items-center gap-2 text-sm'>
              <Switch
                checked={rule.all_groups}
                disabled={!available.length}
                onCheckedChange={(all) =>
                  update(id, {
                    channel_id: id,
                    all_groups: all,
                    groups: all ? [] : available,
                  })
                }
              />
              {t('All Groups')}
            </label>
            <Button
              type='button'
              variant='ghost'
              size='icon'
              aria-label={`${t('Remove')} ${label(id)}`}
              onClick={() => update(id)}
            >
              <Trash2 />
            </Button>
          </div>
        )
      })}
    </section>
  )
}
