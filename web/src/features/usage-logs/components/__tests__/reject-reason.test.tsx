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
import { render, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, test } from 'vitest'

import type { UsageLog } from '../../data/schema'
import type { LogOtherData } from '../../types'
import { DetailsDialog } from '../dialogs/details-dialog'

const queryClients: QueryClient[] = []

function makeLog(other: LogOtherData): UsageLog {
  return {
    id: 1,
    user_id: 1,
    created_at: 1,
    type: 5,
    content: 'request rejected',
    username: 'user',
    token_name: 'token',
    model_name: 'gpt-test',
    quota: 0,
    prompt_tokens: 0,
    completion_tokens: 0,
    use_time: 0,
    is_stream: false,
    channel: 1,
    channel_name: 'channel',
    token_id: 1,
    group: 'default',
    ip: '',
    other: JSON.stringify(other),
    request_id: 'req-1',
    upstream_request_id: '',
  }
}

function renderDetails(isAdmin: boolean, log?: UsageLog): void {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  const freshAt = Date.now() + 60_000
  queryClient.setQueryData(['status'], {}, { updatedAt: freshAt })
  queryClients.push(queryClient)

  render(
    <QueryClientProvider client={queryClient}>
      <DetailsDialog
        log={
          log ??
          makeLog({
            admin_info: {
              reject_reason: 'blocked by channel policy',
            },
          })
        }
        isAdmin={isAdmin}
        isRoot={false}
        open
        onOpenChange={() => undefined}
      />
    </QueryClientProvider>
  )
}

afterEach(() => {
  for (const queryClient of queryClients) {
    queryClient.clear()
  }
  queryClients.length = 0
})

describe('error log upstream and downstream details', () => {
  const upstreamContent = 'status_code=403, insufficient balance'
  const downstreamContent =
    'status_code=503, Upstream service is temporarily unavailable. Please try again later.'

  test('shows both recorded errors and their separate status codes to administrators', () => {
    renderDetails(true, {
      ...makeLog({
        error_code: 'upstream_unavailable',
        error_type: 'upstream_error',
        status_code: 503,
        admin_info: {
          user_content: downstreamContent,
          upstream_error: {
            error_code: 'unknown_error',
            error_type: 'openai_error',
            status_code: 403,
          },
        },
      }),
      content: upstreamContent,
    })
    const upstream = within(
      screen.getByRole('region', { name: 'Upstream error' })
    )
    const downstream = within(
      screen.getByRole('region', { name: 'Downstream error' })
    )
    expect(upstream.getByText(upstreamContent)).toBeInTheDocument()
    expect(upstream.getByText('403')).toBeInTheDocument()
    expect(upstream.getByText('unknown_error')).toBeInTheDocument()
    expect(downstream.getByText(downstreamContent)).toBeInTheDocument()
    expect(downstream.getByText('503')).toBeInTheDocument()
    expect(downstream.getByText('upstream_unavailable')).toBeInTheDocument()
    expect(upstream.queryByText('upstream_unavailable')).toBeNull()
    expect(
      screen.getByText(/not proof of delivery to the client/)
    ).toBeInTheDocument()
  })

  test.each([undefined, '', 'request rejected'])(
    'shows unmodified when alternate content is absent or unchanged (%s)',
    (userContent) => {
      renderDetails(
        true,
        makeLog({ status_code: 524, admin_info: { user_content: userContent } })
      )
      expect(
        within(
          screen.getByRole('region', { name: 'Downstream error' })
        ).getByText('Unmodified')
      ).toBeInTheDocument()
    }
  )

  test('marks incomplete historical conversion metadata as not recorded', () => {
    renderDetails(
      true,
      makeLog({ admin_info: { upstream_error: { status_code: 403 } } })
    )
    const downstream = within(
      screen.getByRole('region', { name: 'Downstream error' })
    )
    expect(downstream.getByText('Not recorded')).toBeInTheDocument()
    expect(downstream.queryByText('Unmodified')).toBeNull()
  })

  test('keeps the customer error detail unchanged and hides administrator metadata', () => {
    renderDetails(false, {
      ...makeLog({
        error_code: 'upstream_unavailable',
        status_code: 503,
        admin_info: {
          user_content: downstreamContent,
          upstream_error: {
            error_code: 'private-upstream-code',
            status_code: 403,
          },
        },
      }),
      content: downstreamContent,
    })
    expect(screen.getByText(downstreamContent)).toBeInTheDocument()
    expect(screen.queryByText('private-upstream-code')).toBeNull()
    expect(screen.queryByText('Upstream error')).toBeNull()
    expect(screen.queryByText('Downstream error')).toBeNull()
    expect(screen.getByText('Content')).toBeInTheDocument()
  })

  test('does not add error sections to other log types', () => {
    renderDetails(true, {
      ...makeLog({ admin_info: { user_content: 'alternate error' } }),
      type: 4,
      content: 'System event',
    })
    expect(screen.getByText('System event')).toBeInTheDocument()
    expect(screen.queryByText('Upstream error')).toBeNull()
    expect(screen.queryByText('Downstream error')).toBeNull()
  })
})

describe('usage log reject reason', () => {
  test('shows the nested admin reject reason to admins', () => {
    renderDetails(true)

    expect(screen.getByText('Reject Reason')).toBeInTheDocument()
    expect(screen.getByText('blocked by channel policy')).toBeInTheDocument()
  })

  test('hides the nested admin reject reason from non-admin users', () => {
    renderDetails(false)

    expect(screen.queryByText('Reject Reason')).toBeNull()
    expect(screen.queryByText('blocked by channel policy')).toBeNull()
  })
})
