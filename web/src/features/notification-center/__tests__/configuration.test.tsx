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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { NotificationCenter } from '../NotificationCenter'
import type { CenterState } from '../types'

const initial: CenterState = {
  rules: [],
  rules_version: 0,
  sources: {},
  deliveries: [],
  pending_events: 0,
  poll_seconds: 30,
  recipients: [{ id: 'phone', name: 'Phone' }],
  catalog: [
    {
      id: 'recharge.received',
      label: 'Recharge received',
      source: 'topups',
      note: '',
      fields: ['customer_name', 'amount_rmb', 'today_total_rmb'],
    },
    {
      id: 'channel.errors',
      label: 'Frequent channel errors',
      source: 'errors',
      note: '',
      fields: ['channel_id', 'error_code', 'count'],
    },
  ],
}

function setup(failSave = false, failLogin = false) {
  let state = structuredClone(initial)
  const requests: { path: string; body: unknown }[] = []
  const fetch = vi
    .spyOn(globalThis, 'fetch')
    .mockImplementation(async (input, options) => {
      const path = String(input)
      const body = options?.body ? JSON.parse(String(options.body)) : undefined
      requests.push({ path, body })
      if (path === '/api/login' && failLogin) {
        return new Response(JSON.stringify({ error: 'Unauthorized' }), {
          status: 401,
        })
      }
      if (path === '/api/rules') {
        if (failSave) {
          return new Response(
            JSON.stringify({ error: 'Settings changed; reload before saving' }),
            { status: 400 }
          )
        }
        state = {
          ...state,
          rules: body.rules,
          rules_version: state.rules_version + 1,
        }
      }
      return new Response(
        JSON.stringify(path === '/api/state' ? state : { success: true }),
        { status: 200 }
      )
    })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <NotificationCenter />
    </QueryClientProvider>
  )
  return { user: userEvent.setup(), requests, fetch, client }
}
async function signIn(user: ReturnType<typeof userEvent.setup>) {
  await user.type(
    screen.getByLabelText('Sidecar administrator token'),
    'fixture-only-admin-secret-with-40-characters'
  )
  await user.click(screen.getByRole('button', { name: 'Sign In' }))
  await screen.findByRole('button', { name: 'Add rule' })
}
afterEach(() => vi.restoreAllMocks())

it('edits a disabled rule, inserts fields, previews and saves only to the sidecar', async () => {
  const storage = vi.spyOn(Storage.prototype, 'setItem')
  const { user, requests, fetch } = setup()
  await signIn(user)
  await user.click(screen.getByRole('button', { name: 'Add rule' }))
  expect(screen.getByRole('switch', { name: 'Enabled' })).not.toBeChecked()
  await user.type(screen.getByLabelText('Name'), 'Recharge alert')
  await user.click(screen.getByLabelText('Notification body'))
  await user.click(
    screen.getByRole('button', { name: /\{\{customer_name\}\}/ })
  )
  expect(screen.getByLabelText('Sample preview')).toHaveTextContent('Alice')
  expect(
    screen.getByRole('button', { name: /\{\{today_total_rmb\}\}/ })
  ).toHaveClass('max-w-full', 'whitespace-normal', 'break-all')
  await user.click(
    screen.getByRole('button', { name: /\{\{today_total_rmb\}\}/ })
  )
  await user.type(
    screen.getByLabelText('Entity IDs (comma-separated)'),
    '42,43'
  )
  await user.click(screen.getByRole('switch', { name: 'Enabled' }))
  await user.click(screen.getByRole('button', { name: 'Save Changes' }))
  await screen.findByText('Saved successfully')
  expect(
    requests.find((request) => request.path === '/api/rules')?.body
  ).toMatchObject({
    version: 0,
    rules: [
      {
        name: 'Recharge alert',
        enabled: true,
        entity_ids: [42, 43],
        body: '{{customer_name}}{{today_total_rmb}}',
      },
    ],
  })
  expect(requests.some((request) => request.path === '/api/test')).toBe(false)
  expect(
    fetch.mock.calls.every(([path]) =>
      ['/api/login', '/api/state', '/api/rules'].includes(String(path))
    )
  ).toBe(true)
  expect(storage).not.toHaveBeenCalled()
  await user.click(screen.getByRole('button', { name: 'Sign Out' }))
  await screen.findByLabelText('Sidecar administrator token')
  expect(requests.at(-1)?.path).toBe('/api/logout')
  expect(screen.queryByDisplayValue('Recharge alert')).not.toBeInTheDocument()
})

it('keeps edited templates when save fails and validates IDs before sending', async () => {
  const { user, requests } = setup(true)
  await signIn(user)
  await user.click(screen.getByRole('button', { name: 'Add rule' }))
  await user.type(screen.getByLabelText('Name'), 'My draft')
  await user.type(screen.getByLabelText('Notification body'), 'keep this draft')
  await user.type(
    screen.getByLabelText('Entity IDs (comma-separated)'),
    'bad ID'
  )
  await user.click(screen.getByRole('button', { name: 'Save Changes' }))
  await screen.findByRole('alert')
  expect(requests.some((request) => request.path === '/api/rules')).toBe(false)
  await user.clear(screen.getByLabelText('Entity IDs (comma-separated)'))
  await user.click(screen.getByRole('button', { name: 'Save Changes' }))
  await screen.findByText('Settings changed; reload before saving')
  expect(screen.getByLabelText('Notification body')).toHaveValue(
    'keep this draft'
  )
})

it('changes event fields, supports conditions and requires confirmation before deleting', async () => {
  const { user } = setup()
  await signIn(user)
  await user.click(screen.getByRole('button', { name: 'Add rule' }))
  await user.selectOptions(
    screen.getByLabelText('Event type'),
    'channel.errors'
  )
  expect(screen.getByLabelText('Notify at error count')).toHaveValue(11)
  expect(
    screen.queryByRole('button', { name: /\{\{customer_name\}\}/ })
  ).not.toBeInTheDocument()
  await user.click(screen.getByRole('button', { name: 'Add condition' }))
  await user.selectOptions(
    screen.getByLabelText('Condition field'),
    'error_code'
  )
  await user.type(screen.getByLabelText('Condition value'), 'rate_limit')
  await user.click(screen.getByRole('button', { name: 'Delete rule' }))
  const dialog = screen.getByRole('alertdialog')
  await user.click(within(dialog).getByRole('button', { name: 'Cancel' }))
  expect(screen.getByLabelText('Condition value')).toHaveValue('rate_limit')
  await user.click(screen.getByRole('button', { name: 'Delete rule' }))
  await user.click(
    within(screen.getByRole('alertdialog')).getByRole('button', {
      name: 'Continue',
    })
  )
  await screen.findByText('No notification rules')
})

it('sends a test only on explicit click', async () => {
  const { user, requests } = setup()
  await signIn(user)
  await user.click(
    screen.getByRole('button', { name: 'Send test notification' })
  )
  await screen.findByText('Test notification queued')
  expect(requests.filter((request) => request.path === '/api/test')).toEqual([
    { path: '/api/test', body: { target: 'phone' } },
  ])
})

it('does not load rules after a rejected login', async () => {
  const { user, requests } = setup(false, true)
  fireEvent.change(screen.getByLabelText('Sidecar administrator token'), {
    target: { value: 'incorrect-fixture-secret-with-40-characters' },
  })
  await user.click(screen.getByRole('button', { name: 'Sign In' }))
  await waitFor(() =>
    expect(screen.getByRole('alert')).toHaveTextContent('Unauthorized')
  )
  expect(requests.some((request) => request.path === '/api/state')).toBe(false)
})
