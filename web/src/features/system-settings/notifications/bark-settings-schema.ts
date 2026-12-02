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

import type { TFunction } from 'i18next'
import { z } from 'zod'

export const barkFields = {
  recharge: [
    'Name',
    'ID',
    'Email',
    'PaidRMB',
    'AddedBalance',
    'RemainingBalance',
    'CumulativePaidRMB',
    'TodayPaidRMB',
    'CustomerTodayPaidRMB',
    'Date',
    'OrderID',
    'PaymentProvider',
  ],
  channel_error: ['Name', 'ID', 'Count', 'ErrorCode', 'StatusCode'],
} as const

export type BarkEvent = keyof typeof barkFields
export type BarkTemplate = { enabled: boolean; title: string; body: string }
export type BarkSettings = Record<BarkEvent, BarkTemplate>

export function defaultBarkSettings(): BarkSettings {
  return {
    recharge: { enabled: true, title: '', body: '' },
    channel_error: { enabled: true, title: '', body: '' },
  }
}

export function createBarkSchema(t: TFunction) {
  function template(event: BarkEvent, limit: number) {
    return z
      .string()
      .refine(
        (value) => new TextEncoder().encode(value).length <= limit,
        t('Bark title or body is too long')
      )
      .refine((value) => {
        let valid = !value.includes('\0')
        const rest = value.replaceAll(
          /\{\{([A-Za-z][A-Za-z0-9]*)\}\}/g,
          (_match, field: string) => {
            if (!(barkFields[event] as readonly string[]).includes(field)) {
              valid = false
            }
            return ''
          }
        )
        return valid && !rest.includes('{{') && !rest.includes('}}')
      }, t('Unknown or invalid Bark template field'))
  }
  function eventSchema(event: BarkEvent) {
    return z.object({
      enabled: z.boolean(),
      title: template(event, 512),
      body: template(event, 8192),
    })
  }
  return z.object({
    recharge: eventSchema('recharge'),
    channel_error: eventSchema('channel_error'),
  })
}

export function parseBarkSettings(
  value: string,
  t: TFunction
): BarkSettings | null {
  if (!value) return defaultBarkSettings()
  try {
    const result = createBarkSchema(t).safeParse({
      ...defaultBarkSettings(),
      ...JSON.parse(value),
    })
    return result.success ? result.data : null
  } catch {
    return null
  }
}

export function barkFieldLabels(t: TFunction): Record<string, string> {
  return {
    Name: t('Name'),
    ID: t('ID'),
    Email: t('Email'),
    PaidRMB: t('This recharge (RMB)'),
    AddedBalance: t('Balance added'),
    RemainingBalance: t('Remaining balance'),
    CumulativePaidRMB: t('Customer lifetime recharges (RMB)'),
    TodayPaidRMB: t('Site recharges today (RMB, Beijing)'),
    CustomerTodayPaidRMB: t('Customer recharges today (RMB, Beijing)'),
    Date: t('Beijing date'),
    OrderID: t('Order ID'),
    PaymentProvider: t('Payment provider'),
    Count: t('Errors in the last minute'),
    ErrorCode: t('Error code'),
    StatusCode: t('HTTP status code'),
  }
}

const sampleValues: Record<string, string> = {
  Name: 'Alice',
  ID: '2',
  Email: 'alice@example.com',
  PaidRMB: '36.00',
  AddedBalance: '$300.00',
  RemainingBalance: '$310.00',
  CumulativePaidRMB: '72.00',
  TodayPaidRMB: '100.00',
  CustomerTodayPaidRMB: '36.00',
  Date: '2026-12-02',
  OrderID: '123',
  PaymentProvider: 'epay',
  Count: '10',
  ErrorCode: 'upstream_error',
  StatusCode: '502',
}

export function barkPreview(value: string): string {
  return value.replaceAll(
    /\{\{([A-Za-z][A-Za-z0-9]*)\}\}/g,
    (_match, field: string) => sampleValues[field] ?? '-'
  )
}

export function barkDefaultTemplates(event: BarkEvent, t: TFunction) {
  const labels = barkFieldLabels(t)
  if (event === 'channel_error') {
    return {
      title: t('Frequent channel errors'),
      body: ['Name', 'ID', 'Count', 'ErrorCode', 'StatusCode']
        .map((field) => `${labels[field]}: {{${field}}}`)
        .join('\n'),
    }
  }
  return {
    title: `${t('Recharge received')}: {{Name}} (#{{ID}})`,
    body: [
      'Name',
      'ID',
      'Email',
      'PaidRMB',
      'AddedBalance',
      'RemainingBalance',
      'CumulativePaidRMB',
      'TodayPaidRMB',
    ]
      .map((field) => `${labels[field]}: {{${field}}}`)
      .join('\n'),
  }
}
