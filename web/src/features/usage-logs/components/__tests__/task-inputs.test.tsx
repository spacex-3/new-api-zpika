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
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import type { TaskLog } from '../../types'
import { TaskDetailsDialog } from '../dialogs/task-details-dialog'

const log = {
  task_id: 'task-input',
  status: 'IN_PROGRESS',
  quota: 0,
  platform: 'video',
  action: 'GENERATE',
  submit_time: 1,
} as TaskLog
let client: QueryClient
function renderDetails(admin: boolean, open = true) {
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <TaskDetailsDialog
        log={log}
        isAdmin={admin}
        isRoot={false}
        open={open}
        onOpenChange={() => {}}
      />
    </QueryClientProvider>
  )
}
afterEach(() => {
  cleanup()
  client?.clear()
  vi.restoreAllMocks()
})
it.each([
  { admin: false, open: true },
  { admin: true, open: false },
])(
  'does not fetch input data for admin=$admin open=$open',
  async ({ admin, open }) => {
    const request = vi.spyOn(api, 'get')
    renderDetails(admin, open)
    if (open) expect(await screen.findByRole('dialog')).toBeVisible()
    expect(screen.queryByText('Recorded task inputs')).not.toBeInTheDocument()
    expect(request).not.toHaveBeenCalled()
  }
)
it('shows saved prompt and reference links, loading media only on explicit preview', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        prompt: 'line one\nline two',
        images: ['https://media.example/ref.png'],
        videos: ['https://media.example/ref.mp4'],
        limited: false,
      },
    },
  })
  const view = renderDetails(true)
  const prompt = await screen.findByRole('region', { name: 'Prompt' })
  expect(prompt).toHaveTextContent('line one line two')
  expect(
    screen.getByRole('link', { name: 'https://media.example/ref.png' })
  ).toHaveAttribute('rel', 'noopener noreferrer')
  expect(document.querySelector('img')).toBeNull()
  expect(document.querySelector('video')).toBeNull()
  const images = within(
    screen.getByRole('region', { name: 'Reference images' })
  )
  fireEvent.click(images.getByRole('button', { name: 'Preview' }))
  expect(images.getByRole('img')).toHaveAttribute(
    'src',
    'https://media.example/ref.png'
  )
  expect(images.getByRole('button', { name: 'Download' })).toHaveAttribute(
    'href',
    'https://media.example/ref.png'
  )
  fireEvent.error(images.getByRole('img'))
  expect(
    images.getByText('Media preview failed. Please try again.')
  ).toBeVisible()
  fireEvent.click(images.getByRole('button', { name: 'Retry' }))
  expect(images.getByRole('img')).toHaveAttribute(
    'src',
    'https://media.example/ref.png'
  )
  fireEvent.click(
    within(screen.getByRole('region', { name: 'Reference videos' })).getByRole(
      'button',
      { name: 'Preview' }
    )
  )
  expect(document.querySelector('video')).toHaveAttribute('controls')
  expect(document.querySelector('video')).toHaveAttribute(
    'src',
    'https://media.example/ref.mp4'
  )
  fireEvent.click(images.getByRole('button', { name: 'Hide preview' }))
  expect(images.queryByRole('img')).not.toBeInTheDocument()
  view.unmount()
})
it('distinguishes missing saved input from a request failure and supports retry', async () => {
  const request = vi
    .spyOn(api, 'get')
    .mockRejectedValueOnce(new Error('offline'))
    .mockResolvedValue({
      data: {
        success: true,
        data: { prompt: '', images: [], videos: [], limited: false },
      },
    })
  renderDetails(true)
  expect(await screen.findByText('Failed to load task inputs')).toBeVisible()
  expect(screen.queryByText('Not recorded')).not.toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: 'Retry' }))
  expect(await screen.findAllByText('Not recorded')).toHaveLength(3)
  expect(request).toHaveBeenCalledTimes(2)
})
it('renders long prompts as text and does not navigate to unsafe reference schemes', async () => {
  const prompt = `<script>alert(1)</script>\n${'test '.repeat(2000)}`
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        prompt,
        images: ['javascript:alert(1)'],
        videos: ['file:///private'],
        limited: true,
      },
    },
  })
  renderDetails(true)
  const section = await screen.findByRole('region', { name: 'Prompt' })
  expect(section.querySelector('script')).toBeNull()
  expect(section.querySelector('p')).toHaveClass(
    'overflow-auto',
    'whitespace-pre-wrap'
  )
  expect(section.querySelector('p')?.textContent).toBe(prompt)
  expect(screen.queryByRole('link')).not.toBeInTheDocument()
  expect(
    screen.getByText(
      'Only text and web links are retained. Uploaded files, Base64 media and oversized input may be omitted.'
    )
  ).toBeVisible()
})

it('previews generated images and videos inside successful task details without fetching administrator inputs for customers', async () => {
  const access = 'a'.repeat(43)
  const base = `https://site.example/v1/tasks/task-input/artifacts`
  const request = vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (String(url).endsWith('/artifacts')) {
      return {
        data: {
          success: true,
          data: {
            task_id: 'task-input',
            artifacts: [
              {
                key: 'image-1',
                type: 'image',
                content_url: `${base}/image-1/content?access=${access}`,
              },
              {
                key: 'video-1',
                type: 'video',
                content_url: `${base}/video-1/content?access=${access}`,
              },
            ],
          },
        },
      }
    }
    throw new Error('Unexpected input request')
  })
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={client}>
      <TaskDetailsDialog
        log={{ ...log, status: 'SUCCESS' }}
        isAdmin={false}
        isRoot={false}
        open
        onOpenChange={() => {}}
      />
    </QueryClientProvider>
  )
  expect(await screen.findByRole('img')).toHaveAttribute(
    'src',
    `${base}/image-1/content?access=${access}`
  )
  expect(document.querySelector('video')).toHaveAttribute(
    'src',
    `${base}/video-1/content?access=${access}`
  )
  expect(document.querySelector('video')).toHaveAttribute('controls')
  expect(document.querySelector('video')).not.toHaveAttribute('autoplay')
  expect(request).toHaveBeenCalledTimes(1)
  expect(screen.queryByText('Recorded task inputs')).not.toBeInTheDocument()
})
it('explains the configured retention and omitted file uploads', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        prompt: 'new prompt',
        images: ['https://r2.example/reference.png'],
        videos: [],
        limited: true,
        retention_days: 7,
      },
    },
  })
  renderDetails(true)
  expect(
    await screen.findByText(
      'New task input records are kept for 7 days and then automatically deleted. Reference links may expire earlier.'
    )
  ).toBeVisible()
  expect(
    screen.getByText(
      'Only text and web links are retained. Uploaded files, Base64 media and oversized input may be omitted.'
    )
  ).toBeVisible()
})
