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
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import {
  flexRender,
  getCoreRowModel,
  useReactTable,
} from '@tanstack/react-table'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { formatLogQuota } from '@/lib/format'
import { useAuthStore } from '@/stores/auth-store'

import { fetchLogsByCategory } from '../../lib/utils'
import type { TaskLog } from '../../types'
import { useTaskLogsColumns } from '../columns/task-logs-columns'
import { TaskDetailsDialog } from '../dialogs/task-details-dialog'
import { TaskLogsFilterBar } from '../task-logs-filter-bar'
import { UsageLogsProvider } from '../usage-logs-provider'

const captureDescriptor = Object.getOwnPropertyDescriptor(
  HTMLElement.prototype,
  'setPointerCapture'
)
beforeEach(() => {
  Object.defineProperty(HTMLElement.prototype, 'setPointerCapture', {
    configurable: true,
    value: vi.fn(),
  })
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
})
function FilterFixture() {
  const table = useReactTable({
    data: [],
    columns: [],
    getCoreRowModel: getCoreRowModel(),
  })
  return (
    <UsageLogsProvider>
      <TaskLogsFilterBar table={table} logCategory='task' />
    </UsageLogsProvider>
  )
}
async function renderFilter(
  initialEntry = '/usage-logs/task?model=retired&page=3'
) {
  const root = createRootRoute()
  const auth = createRoute({ getParentRoute: () => root, id: '_authenticated' })
  const logs = createRoute({
    getParentRoute: () => auth,
    path: '/usage-logs/$section',
    component: FilterFixture,
    validateSearch: (search: Record<string, unknown>) => search,
  })
  const router = createRouter({
    routeTree: root.addChildren([auth.addChildren([logs])]),
    history: createMemoryHistory({ initialEntries: [initialEntry] }),
  })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  await screen.findByRole('button', { name: 'Search' })
  return router
}
afterEach(() => {
  if (captureDescriptor) {
    Object.defineProperty(
      HTMLElement.prototype,
      'setPointerCapture',
      captureDescriptor
    )
  } else {
    Reflect.deleteProperty(HTMLElement.prototype, 'setPointerCapture')
  }
  cleanup()
  vi.restoreAllMocks()
  useAuthStore.getState().auth.setUser(null)
})
it('searches channel names but submits the chosen ID, including duplicate names', async () => {
  useAuthStore.getState().auth.setUser({ id: 1, username: 'admin', role: 10 })
  const get = vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: [
        { id: 12, name: 'East' },
        { id: 19, name: 'East' },
      ],
    },
  })
  const router = await renderFilter(
    '/usage-logs/task?startTime=1700000000000&endTime=1700003600000'
  )
  const input = await screen.findByRole('combobox', { name: 'Channel' })
  await userEvent.type(input, 'eas')
  await userEvent.click(await screen.findByRole('option', { name: 'East #19' }))
  expect(get).toHaveBeenCalledWith(
    '/api/task/suggestions',
    expect.objectContaining({
      params: expect.objectContaining({
        field: 'channel',
        start_timestamp: 1700000000,
      }),
    })
  )
  await userEvent.click(screen.getByRole('button', { name: 'Search' }))
  await waitFor(() =>
    expect(String(router.state.location.search.channel)).toBe('19')
  )
  await userEvent.clear(input)
  await userEvent.type(input, '555{Enter}')
  await waitFor(() =>
    expect(String(router.state.location.search.channel)).toBe('555')
  )
})

it.each([false, true])(
  'restores, applies and clears the administrator model filter (mobile=%s)',
  async (mobile) => {
    useAuthStore.getState().auth.setUser({ id: 1, username: 'admin', role: 10 })
    if (mobile) {
      const original = window.matchMedia
      vi.spyOn(window, 'matchMedia').mockImplementation((query) => ({
        ...original(query),
        matches: query === '(max-width: 640px)',
      }))
    }
    const router = await renderFilter()
    if (mobile) {
      await userEvent.click(screen.getByRole('button', { name: /^Filter/ }))
    }
    const input = await screen.findByRole('combobox', { name: 'Request Model' })
    expect(input).toHaveValue('retired')
    await userEvent.clear(input)
    await userEvent.type(input, '  doubao-seedance-2-0-mini-260615  ')
    expect(router.state.location.search).toMatchObject({
      model: 'retired',
      page: 3,
    })
    await userEvent.keyboard('{Enter}')
    await waitFor(() =>
      expect(router.state.location.search).toMatchObject({
        model: 'doubao-seedance-2-0-mini-260615',
        page: 1,
      })
    )
    await userEvent.click(screen.getByRole('button', { name: 'Reset' }))
    await waitFor(() =>
      expect(router.state.location.search).not.toHaveProperty('model')
    )
  }
)
it('looks up token names within the selected interval and applies a selected name', async () => {
  useAuthStore.getState().auth.setUser({ id: 1, username: 'admin', role: 10 })
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: ['daily-backup'] },
  })
  const router = await renderFilter(
    '/usage-logs/task?startTime=1700000000000&endTime=1700003600000'
  )
  expect(api.get).not.toHaveBeenCalled()
  const input = screen.getByRole('combobox', { name: 'Token Name' })
  await userEvent.type(input, 'back')
  await userEvent.click(
    await screen.findByRole('option', { name: 'daily-backup' })
  )
  expect(api.get).toHaveBeenCalledWith(
    '/api/task/suggestions',
    expect.objectContaining({
      params: {
        field: 'token_name',
        q: 'back',
        start_timestamp: 1700000000,
        end_timestamp: 1700003600,
      },
    })
  )
  await userEvent.click(screen.getByRole('button', { name: 'Search' }))
  await waitFor(() =>
    expect(router.state.location.search).toMatchObject({
      token: 'daily-backup',
      page: 1,
    })
  )
})

it('does not show the administrator model filter in personal logs', async () => {
  await renderFilter()
  expect(
    screen.queryByRole('combobox', { name: 'Request Model' })
  ).not.toBeInTheDocument()
})
it.each([true, false])(
  'forwards model_name only to the administrator task endpoint (admin=%s)',
  async (isAdmin) => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: { success: true, data: { items: [], total: 0 } },
    })
    await fetchLogsByCategory({
      logCategory: 'task',
      isAdmin,
      page: 2,
      pageSize: 10,
      searchParams: { model: 'gpt-image-2' },
      columnFilters: [],
    })
    const [path] = vi.mocked(api.get).mock.calls[0]
    const url = new URL(path, 'https://example.test')
    expect(url.pathname).toBe(isAdmin ? '/api/task' : '/api/task/self')
    expect(url.searchParams.get('model_name')).toBe(
      isAdmin ? 'gpt-image-2' : null
    )
  }
)
function ModelFixture(props: { name?: string }) {
  const columns = useTaskLogsColumns(true, false)
  const table = useReactTable({
    data: [
      {
        properties: {
          origin_model_name: props.name,
          upstream_model_name: 'internal-alias',
        },
      } as TaskLog,
    ],
    columns,
    getCoreRowModel: getCoreRowModel(),
  })
  const cell = table
    .getRowModel()
    .rows[0].getAllCells()
    .find((cell) => cell.column.id === 'model')
  if (!cell) throw new Error('Request model column missing')
  return <>{flexRender(cell.column.columnDef.cell, cell.getContext())}</>
}
it('shows the requested model and leaves missing historical names blank', () => {
  const name = 'doubao-seedance-2-0-mini-260615'
  const view = render(<ModelFixture name={name} />)
  expect(screen.getByText(name)).toBeVisible()
  expect(
    screen.getByText(name).closest('[data-slot="status-badge"]')
  ).toHaveClass('[&_.line-clamp-2]:line-clamp-none')
  expect(screen.queryByText('internal-alias')).not.toBeInTheDocument()
  view.rerender(<ModelFixture />)
  expect(screen.getByText('-')).toBeVisible()
  expect(screen.queryByText('internal-alias')).not.toBeInTheDocument()
})

function ChargeFixture(props: {
  admin: boolean
  status: string
  quota: number
}) {
  const table = useReactTable({
    data: [{ status: props.status, quota: props.quota } as TaskLog],
    columns: useTaskLogsColumns(props.admin, false),
    getCoreRowModel: getCoreRowModel(),
  })
  const cell = table
    .getRowModel()
    .rows[0].getAllCells()
    .find((cell) => cell.column.id === 'quota')
  if (!cell) throw new Error('Final charge column missing')
  return <>{flexRender(cell.column.columnDef.cell, cell.getContext())}</>
}
it.each([false, true])(
  'shows recorded terminal charges and pending settlement for admin=%s',
  (admin) => {
    const view = render(
      <ChargeFixture admin={admin} status='SUCCESS' quota={12500} />
    )
    expect(screen.getByText(formatLogQuota(12500))).toBeVisible()
    view.rerender(<ChargeFixture admin={admin} status='FAILURE' quota={0} />)
    expect(screen.getByText(formatLogQuota(0))).toBeVisible()
    view.rerender(
      <ChargeFixture admin={admin} status='FAILURE' quota={12500} />
    )
    expect(screen.getByText(formatLogQuota(12500))).toBeVisible()
    view.rerender(
      <ChargeFixture admin={admin} status='IN_PROGRESS' quota={12500} />
    )
    expect(screen.getByText('Pending settlement')).toBeVisible()
    expect(screen.queryByText(formatLogQuota(12500))).not.toBeInTheDocument()
  }
)

it.each([false, true])(
  'shows final charge in task details for admin=%s',
  async (admin) => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        success: true,
        data: { prompt: '', images: [], videos: [], limited: false },
      },
    })
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    render(
      <QueryClientProvider client={client}>
        <TaskDetailsDialog
          log={
            {
              task_id: 'task-charge',
              platform: 'video',
              status: 'SUCCESS',
              quota: 12500,
              submit_time: 1,
              action: 'GENERATE',
            } as TaskLog
          }
          isAdmin={admin}
          isRoot={false}
          open
          onOpenChange={() => {}}
        />
      </QueryClientProvider>
    )
    expect(await screen.findByRole('dialog')).toBeVisible()
    expect(screen.getByText('Final Charge')).toBeVisible()
    expect(screen.getByText(formatLogQuota(12500))).toBeVisible()
    expect(screen.queryByText('Quota')).not.toBeInTheDocument()
  }
)
