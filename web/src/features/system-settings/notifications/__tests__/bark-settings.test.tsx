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
import { useState } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { defaultBarkSettings } from '../bark-settings-schema'
import { BarkSettingsSection } from '../bark-settings-section'

function Fixture(props: { value: string }) {
  const [actions, setActions] = useState<HTMLDivElement | null>(null)
  return (
    <SettingsPageProvider actionsContainer={actions}>
      <div ref={setActions} />
      <BarkSettingsSection value={props.value} />
    </SettingsPageProvider>
  )
}

function setup(value = '') {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <Fixture value={value} />
    </QueryClientProvider>
  )
  return userEvent.setup()
}

afterEach(() => vi.restoreAllMocks())

describe('Bark notification configuration', () => {
  it('previews the recharge amount first and keeps customer identity only in the title', () => {
    setup()
    const recharge = within(
      screen.getByRole('group', { name: 'Recharge received' })
    )
    const preview = recharge.getByLabelText('Sample preview')
    expect(preview).toHaveTextContent('Recharge received: Alice (#2)')
    const body =
      preview.textContent?.split('Recharge received: Alice (#2)')[1] ?? ''
    expect(body).toMatch(
      /^This recharge \(RMB\): 36.00\s*Email: alice@example.com/
    )
    expect(body).not.toContain('Name:')
    expect(body).not.toContain('ID:')
  })

  it('appends selected fields, previews sample values and saves both event templates atomically', async () => {
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = setup()
    const recharge = within(
      screen.getByRole('group', { name: 'Recharge received' })
    )
    await user.click(
      recharge.getByRole('textbox', { name: 'Notification title' })
    )
    await user.click(recharge.getByRole('button', { name: 'Name {{Name}}' }))
    expect(
      recharge.getByRole('textbox', { name: 'Notification title' })
    ).toHaveValue('{{Name}}')
    expect(recharge.getByLabelText('Sample preview')).toHaveTextContent('Alice')
    await user.click(
      recharge.getByRole('textbox', { name: 'Notification body' })
    )
    await user.click(
      recharge.getByRole('button', {
        name: 'Site recharges today (RMB, Beijing) {{TodayPaidRMB}}',
      })
    )
    expect(recharge.getByLabelText('Sample preview')).toHaveTextContent(
      '100.00'
    )
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))
    await waitFor(() =>
      expect(put).toHaveBeenCalledWith('/api/option/', {
        key: 'BarkNotifications',
        value: JSON.stringify({
          recharge: {
            enabled: true,
            title: '{{Name}}',
            body: '{{TodayPaidRMB}}',
          },
          channel_error: defaultBarkSettings().channel_error,
        }),
      })
    )
    expect(put).toHaveBeenCalledTimes(1)
    await waitFor(() =>
      expect(
        screen.getByRole('button', { name: 'Save Changes' })
      ).toBeDisabled()
    )
  })

  it('rejects unknown fields and oversized UTF-8 titles before sending a request', async () => {
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = setup()
    const body = screen.getAllByRole('textbox', {
      name: 'Notification body',
    })[0]
    fireEvent.change(body, { target: { value: '{{SQL}}' } })
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))
    expect(
      await screen.findByText('Unknown or invalid Bark template field')
    ).toBeVisible()
    expect(body).toHaveAttribute('aria-invalid', 'true')
    fireEvent.change(body, { target: { value: '' } })
    fireEvent.change(
      screen.getAllByRole('textbox', { name: 'Notification title' })[0],
      { target: { value: '充'.repeat(171) } }
    )
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))
    expect(
      await screen.findByText('Bark title or body is too long')
    ).toBeVisible()
    expect(put).not.toHaveBeenCalled()
  })

  it('retains the draft when saving fails and allows retry', async () => {
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValueOnce({
        data: { success: false, message: 'Database unavailable' },
      })
      .mockResolvedValueOnce({ data: { success: true } })
    const user = setup()
    const title = screen.getAllByRole('textbox', {
      name: 'Notification title',
    })[0]
    fireEvent.change(title, { target: { value: 'Draft' } })
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Save Changes' })).toBeEnabled()
    )
    expect(title).toHaveValue('Draft')
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))
    await waitFor(() => expect(put).toHaveBeenCalledTimes(2))
  })

  it('loads saved switches and templates, supports keyboard toggling and restores defaults only after save', async () => {
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const values = defaultBarkSettings()
    values.recharge = { enabled: false, title: 'Saved', body: '{{PaidRMB}}' }
    const user = setup(JSON.stringify(values))
    const toggle = screen.getByRole('switch', { name: 'Recharge received' })
    const title = screen.getAllByRole('textbox', {
      name: 'Notification title',
    })[0]
    expect(toggle).not.toBeChecked()
    expect(title).toBeDisabled()
    expect(title).toHaveValue('Saved')
    await user.click(
      screen.getByRole('button', { name: 'Restore default templates' })
    )
    expect(toggle).not.toBeChecked()
    expect(title).toHaveValue('')
    toggle.focus()
    await user.keyboard(' ')
    expect(toggle).toBeChecked()
    expect(title).toBeEnabled()
    await user.click(
      screen.getByRole('button', { name: 'Restore default templates' })
    )
    expect(title).toHaveValue('')
    expect(put).not.toHaveBeenCalled()
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))
    await waitFor(() =>
      expect(put).toHaveBeenCalledWith('/api/option/', {
        key: 'BarkNotifications',
        value: JSON.stringify(defaultBarkSettings()),
      })
    )
  })

  it('reports invalid stored configuration without silently overwriting it', () => {
    const put = vi.spyOn(api, 'put')
    setup('broken json')
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Invalid Bark notification settings'
    )
    expect(
      screen.queryByRole('button', { name: 'Save Changes' })
    ).not.toBeInTheDocument()
    expect(put).not.toHaveBeenCalled()
  })
})
