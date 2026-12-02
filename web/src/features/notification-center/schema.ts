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
import { z } from 'zod'

import type { CenterState, Rule } from './types'

export const loginSchema = z.object({ token: z.string().min(32).max(256) })
export const rulesSchema = z.object({
  rules: z
    .array(
      z.object({
        id: z.string().regex(/^[a-zA-Z0-9_-]{1,64}$/),
        name: z.string().trim().min(1).max(200),
        enabled: z.boolean(),
        event: z.string().min(1),
        target: z.string().min(1),
        entity_ids: z
          .string()
          .refine(
            (value) =>
              value.trim() === '' ||
              (value
                .split(',')
                .every(
                  (id) =>
                    /^[1-9]\d*$/.test(id.trim()) &&
                    Number.isSafeInteger(Number(id))
                ) &&
                value.split(',').length <= 100)
          ),
        conditions: z
          .array(
            z.object({
              field: z.string().min(1),
              op: z.enum(['eq', 'ne', 'contains', 'gte', 'lte']),
              value: z.string().max(256),
            })
          )
          .max(8),
        title: z.string().max(512),
        body: z.string().max(8192),
        cooldown: z.number().int().min(0).max(86400),
        window: z.number().int().min(10).max(3600),
        threshold: z.number().min(0),
      })
    )
    .max(50),
})
export type RulesForm = z.infer<typeof rulesSchema>
export function formRules(rules: Rule[]): RulesForm {
  return {
    rules: rules.map((rule) => ({
      ...rule,
      conditions: rule.conditions ?? [],
      entity_ids: (rule.entity_ids ?? []).join(','),
    })) as RulesForm['rules'],
  }
}
export function newRule(data: CenterState): RulesForm['rules'][number] {
  return {
    id: crypto.randomUUID(),
    name: '',
    enabled: false,
    event: data.catalog[0]?.id ?? '',
    target: data.recipients[0]?.id ?? '',
    entity_ids: '',
    conditions: [],
    title: '',
    body: '',
    cooldown: 300,
    window: 60,
    threshold: 11,
  }
}
export function samplePreview(template: string): string {
  const samples: Record<string, string> = {
    customer_name: 'Alice',
    customer_id: '42',
    email: 'alice@example.invalid',
    amount_rmb: '36.00',
    balance_added: '300',
    today_total_rmb: '136.00',
    remaining_balance: '310',
    channel_id: '115',
    channel_name: 'Channel 115',
    error_code: 'rate_limit',
    http_status: '429',
    count: '11',
  }
  return template.replaceAll(
    /\{\{([a-z][a-z0-9_]*)\}\}/g,
    (_, field: string) => samples[field] ?? `[${field}]`
  )
}
