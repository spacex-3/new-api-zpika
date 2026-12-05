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
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

export type MailAudience = {
  mode: 'selected' | 'filtered' | 'all'
  ids?: number[]
  keyword?: string
  group?: string
  role?: number
  status?: number
}
export type MailJob = {
  id: string
  subject: string
  body: string
  created: number
  status: string
  skipped: number
  counts: Record<string, number>
  recipients: { id: number; email: string; status: string; reason?: string }[]
}
export type GroupResult = { id: number; status: string }

export async function batchUserGroup(
  ids: number[],
  group: string
): Promise<GroupResult[]> {
  const { data } = await api.post('/api/user/batch/group', { ids, group })
  return requireServerSuccess(data).data
}
export async function prepareUserMail(
  audience: MailAudience,
  subject: string,
  body: string
): Promise<MailJob> {
  const { data } = await api.post('/api/user/mail/preview', {
    audience,
    subject,
    body,
  })
  return requireServerSuccess(data).data
}
export async function listUserMail(): Promise<MailJob[]> {
  const { data } = await api.get('/api/user/mail/jobs')
  return requireServerSuccess(data).data
}
export async function actUserMail(
  id: string,
  action: string
): Promise<MailJob> {
  const { data } = await api.post(
    `/api/user/mail/jobs/${encodeURIComponent(id)}`,
    { action }
  )
  return requireServerSuccess(data).data
}
