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
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { UserMailDialog } from '../user-mail-dialog'

const clients: QueryClient[] = []
afterEach(() => {
  clients.splice(0).forEach((client) => client.clear())
  vi.restoreAllMocks()
})

it('previews a fixed audience, escapes content, and confirms before queuing email', async () => {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  clients.push(client)
  const job = {
    id: 'job-fixture',
    subject: 'Group notice',
    body: '<script>test</script>',
    counts: { total: 2, pending: 2 },
    skipped: 1,
    status: 'draft',
    recipients: [],
    created: 1,
  }
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValue({ data: { success: true, data: job } })
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: [{ ...job, status: 'queued' }] },
  })
  const user = userEvent.setup()
  const { container } = render(
    <QueryClientProvider client={client}>
      <UserMailDialog
        audience={{ mode: 'selected', ids: [2, 3, 4] }}
        onClose={() => {}}
      />
    </QueryClientProvider>
  )
  await user.type(screen.getByLabelText('Subject'), 'Group notice')
  await user.type(screen.getByLabelText('Content'), '<script>test</script>')
  await user.click(screen.getByRole('button', { name: 'Preview recipients' }))
  expect(
    await screen.findByText('Recipients: 2; skipped: 1')
  ).toBeInTheDocument()
  expect(post).toHaveBeenCalledWith('/api/user/mail/preview', {
    audience: { mode: 'selected', ids: [2, 3, 4] },
    subject: 'Group notice',
    body: '<script>test</script>',
  })
  expect(container.querySelector('script')).toBeNull()
  expect(post).toHaveBeenCalledTimes(1)
  await user.click(screen.getByRole('button', { name: 'Send notification' }))
  expect(post).toHaveBeenCalledTimes(1)
  await user.click(screen.getByRole('button', { name: 'Continue' }))
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith('/api/user/mail/jobs/job-fixture', {
      action: 'send',
    })
  )
  expect(await screen.findByText('Queued')).toBeInTheDocument()
})
