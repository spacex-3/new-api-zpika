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
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it } from 'vitest'

import { ModelDetailsApi } from '../components/model-details-api'
import type { PricingModel } from '../types'

const clients: QueryClient[] = []
const model: PricingModel = {
  id: 1,
  model_name: 'gemini-3-pro-image-preview',
  quota_type: 0,
  model_ratio: 1,
  completion_ratio: 1,
  enable_groups: ['default'],
  supported_endpoint_types: ['openai'],
}
function show(name: string, endpointTypes?: string[]) {
  const client = new QueryClient({
    defaultOptions: { queries: { enabled: false, retry: false } },
  })
  clients.push(client)
  return render(
    <QueryClientProvider client={client}>
      <ModelDetailsApi
        model={{
          ...model,
          model_name: name,
          ...(endpointTypes ? { supported_endpoint_types: endpointTypes } : {}),
        }}
        endpointMap={{
          openai: { path: '/v1/chat/completions', method: 'POST' },
        }}
      />
    </QueryClientProvider>
  )
}
afterEach(() => {
  clients.forEach((client) => client.clear())
  clients.length = 0
})

it.each([
  'gemini-3-pro-image-preview',
  'gemini-3.1-flash-image-preview',
  'gemini-nano-banana-3',
])(
  'shows asynchronous images and query instructions for %s despite legacy chat metadata',
  (name) => {
    const { container } = show(name)
    expect(container.textContent).toContain('/v1/images/generations')
    expect(container.textContent).toContain('"async": true')
    expect(container.textContent).toContain('/v1/images/generations/TASK_ID')
    expect(container.textContent).not.toContain('/v1/chat/completions')
  }
)

it('switches image modes and languages without retaining an unrelated request body', async () => {
  const user = userEvent.setup()
  const { container } = show(model.model_name)
  await user.click(screen.getByRole('tab', { name: 'Synchronous image' }))
  expect(container.textContent).not.toContain('"async": true')
  expect(container.textContent).not.toContain('TASK_ID')
  await user.click(screen.getByRole('tab', { name: 'Reference image' }))
  expect(container.textContent).toContain('/v1/images/edits')
  expect(container.textContent).toContain('"images"')
  await user.click(screen.getByRole('tab', { name: 'Python' }))
  expect(container.textContent).toContain('json.loads(')
  expect(container.textContent).toContain('urllib.request')
  expect(container.textContent).not.toContain('chat.completions')
  expect(
    within(screen.getByRole('tablist', { name: 'Example mode' })).getByRole(
      'tab',
      { selected: true }
    )
  ).toHaveTextContent('Reference image')
})

it.each([
  'doubao-seedance-2-0-260128',
  'doubao-seedance-2-0-fast-260128',
  'doubao-seedance-2-0-mini-260615',
  'doubao-seedance-2-5-260628',
])('shows Seedance JSON and separate video query for %s', (name) => {
  const { container } = show(name)
  expect(container.textContent).toContain('/v1/videos')
  expect(container.textContent).toContain('"prompt"')
  expect(container.textContent).toContain('"metadata"')
  expect(container.textContent).toContain('"resolution": "720p"')
  expect(container.textContent).toContain('/v1/videos/TASK_ID')
  expect(container.textContent).not.toContain('"messages"')
})

it('uses the documented MiniMax fields and preserves the public model name', () => {
  const { container } = show('MiniMax-H3')
  expect(container.textContent).toContain('"model": "MiniMax-H3"')
  expect(container.textContent).toContain('"resolution": "768P"')
  expect(container.textContent).toContain('"aspect_ratio": "16:9"')
  expect(container.textContent).not.toContain('mm5-')
})

it.each(['gpt-4o', 'gemini-3.7-flash', 'minimax-m2'])(
  'preserves chat examples for %s',
  (name) => {
    const { container } = show(name)
    expect(container.textContent).toContain('/v1/chat/completions')
    expect(container.textContent).toContain('"messages"')
    expect(container.textContent).not.toContain('/v1/videos')
  }
)

it('keeps the selected mode accessible by keyboard and changes to the video query when switching models', async () => {
  const user = userEvent.setup()
  const view = show(model.model_name)
  await user.click(screen.getByRole('tab', { name: 'Asynchronous image' }))
  await user.keyboard('{ArrowRight}{Enter}')
  expect(
    screen.getByRole('tab', { name: 'Synchronous image' })
  ).toHaveAttribute('aria-selected', 'true')
  expect(view.container.textContent).not.toContain('TASK_ID')
  view.rerender(
    <QueryClientProvider client={clients[0]}>
      <ModelDetailsApi
        model={{ ...model, model_name: 'MiniMax-H3' }}
        endpointMap={{}}
      />
    </QueryClientProvider>
  )
  expect(screen.getByRole('tab', { name: 'Video generation' })).toHaveAttribute(
    'aria-selected',
    'true'
  )
  expect(view.container.textContent).toContain('/v1/videos/TASK_ID')
  expect(view.container.textContent).not.toContain('/v1/images/')
})

it.each(['TypeScript', 'JavaScript'])(
  'shows authenticated submit and GET-only query samples in %s',
  async (language) => {
    const user = userEvent.setup()
    const { container } = show('doubao-seedance-2-5-260628')
    await user.click(screen.getByRole('tab', { name: language }))
    expect(container.textContent).toContain('Bearer ${process.env.NEW_API_KEY}')
    expect(container.textContent).toContain("method: 'POST'")
    expect(container.textContent).toContain("method: 'GET'")
    expect(container.textContent).toContain('if (!response.ok)')
    await user.click(screen.getByRole('tab', { name: 'Reference image' }))
    expect(container.textContent).toContain('"role": "reference_image"')
    expect(container.textContent).not.toContain('"messages"')
  }
)

it.each([
  [
    'future-banana-model',
    'image-task',
    '/v1/images/generations',
    '"quality": "1k"',
  ],
  [
    'future-seedance-model',
    'seedance-video-task',
    '/v1/videos',
    '"resolution": "720p"',
  ],
  [
    'future-minimax-model',
    'minimax-video-task',
    '/v1/videos',
    '"resolution": "768P"',
  ],
])(
  'uses the configured media template for a new model %s',
  (name, type, path, parameter) => {
    const { container } = show(name, ['openai', type])
    expect(container.textContent).toContain(path)
    expect(container.textContent).toContain(parameter)
    expect(container.textContent).toContain(`"model": "${name}"`)
    expect(container.textContent).toContain('TASK_ID')
    expect(container.textContent).not.toContain('/v1/chat/completions')
  }
)

it('keeps chat examples for an unknown endpoint template', () => {
  const { container } = show('future-chat-model', ['openai', 'unknown-task'])
  expect(container.textContent).toContain('/v1/chat/completions')
  expect(container.textContent).not.toContain('/v1/images/generations')
})
