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
export type Condition = { field: string; op: string; value: string }
export type Rule = {
  id: string
  name: string
  enabled: boolean
  event: string
  target: string
  entity_ids: number[]
  conditions: Condition[]
  title: string
  body: string
  cooldown: number
  window: number
  threshold: number
  since?: number
}
export type EventSpec = {
  id: string
  label: string
  source: string
  fields: string[]
  note: string
}
export type CenterState = {
  rules: Rule[]
  rules_version: number
  catalog: EventSpec[]
  sources: Record<string, { last_success: number; error: string; rows: number }>
  deliveries: {
    id: string
    rule_name: string
    event: string
    status: string
    reason: string
    attempts: number
    title: string
    body: string
    created_at: number
  }[]
  recipients: { id: string; name: string }[]
  pending_events: number
  poll_seconds: number
}

// This client deliberately avoids the host API interceptors and host session.
export async function centerRequest<T>(
  path: string,
  body?: unknown,
  method = 'POST',
  token?: string
): Promise<T> {
  const headers: Record<string, string> = {
    'X-Notification-Center': '1',
    'Content-Type': 'application/json',
  }
  if (token) headers.Authorization = `Bearer ${token}`
  const response = await fetch(`/api/${path}`, {
    method: body === undefined && !token ? 'GET' : method,
    credentials: 'same-origin',
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
    signal: AbortSignal.timeout(15000),
  })
  const result = await response.json()
  if (!response.ok) throw new Error(result.error || 'Request failed')
  return result as T
}
