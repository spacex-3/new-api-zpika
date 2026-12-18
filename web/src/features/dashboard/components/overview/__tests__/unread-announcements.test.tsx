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
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { it, expect, vi, afterEach, beforeAll, afterAll } from 'vitest'

import { api } from '@/lib/api'

import { UnreadAnnouncements } from '../unread-announcements'

const animations = Object.getOwnPropertyDescriptor(
  HTMLElement.prototype,
  'getAnimations'
)
beforeAll(() =>
  Object.defineProperty(HTMLElement.prototype, 'getAnimations', {
    configurable: true,
    value: () => [],
  })
)
afterAll(() => {
  if (animations) {
    Object.defineProperty(HTMLElement.prototype, 'getAnimations', animations)
  } else Reflect.deleteProperty(HTMLElement.prototype, 'getAnimations')
})
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})
function mount() {
  const client = new QueryClient()
  return render(
    <QueryClientProvider client={client}>
      <UnreadAnnouncements userId={12} />
    </QueryClientProvider>
  )
}
const items = ['newest', 'older'].map((key) => ({
  key,
  item: { content: key },
}))
const response = (data: typeof items) => ({ data: { success: true, data } })

it('only acknowledges the visible item on explicit read and closes after the last one', async () => {
  vi.spyOn(api, 'get').mockResolvedValue(response(items))
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValueOnce(response(items.slice(1)))
    .mockResolvedValueOnce(response([]))
  mount()
  await screen.findByText('newest')
  await userEvent.click(
    screen.getByRole('button', { name: 'Next announcement' })
  )
  await screen.findByText('older')
  await userEvent.click(
    screen.getByRole('button', { name: 'Previous announcement' })
  )
  expect(post).not.toHaveBeenCalled()
  await userEvent.click(screen.getByRole('button', { name: 'Mark as read' }))
  await screen.findByText('older')
  expect(post).toHaveBeenCalledWith('/api/user/announcements/read', {
    key: 'newest',
  })
  await userEvent.click(screen.getByRole('button', { name: 'Mark as read' }))
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
})
it('dismisses until the next entry without marking anything read', async () => {
  vi.spyOn(api, 'get').mockResolvedValue(response(items))
  const post = vi.spyOn(api, 'post')
  const view = mount()
  await screen.findByText('newest')
  await userEvent.keyboard('{Escape}')
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  expect(post).not.toHaveBeenCalled()
  view.unmount()
  mount()
  await screen.findByText('newest')
})
