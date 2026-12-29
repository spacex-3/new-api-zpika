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
import { fireEvent, render, screen } from '@testing-library/react'
import { createInstance } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { expect, it, vi } from 'vitest'

import en from '@/i18n/locales/en.json'

import { AmountOptionsVisualEditor } from '../integrations/amount-options-visual-editor'

it('accepts whole USD shortcuts by keyboard and lets an admin remove a shortcut', async () => {
  const i18n = createInstance()
  await i18n
    .use(initReactI18next)
    .init({ lng: 'en', resources: { en }, nsSeparator: false })
  const onChange = vi.fn()
  render(
    <I18nextProvider i18n={i18n}>
      <AmountOptionsVisualEditor
        wholeUSD
        value='[100,500]'
        onChange={onChange}
      />
    </I18nextProvider>
  )
  const input = screen.getByRole('spinbutton', { name: 'Add new amount' })
  fireEvent.change(input, { target: { value: '300.5' } })
  expect(screen.getByRole('button', { name: 'Add' })).toBeDisabled()
  fireEvent.keyDown(input, { key: 'Enter' })
  expect(onChange).not.toHaveBeenCalled()
  fireEvent.change(input, { target: { value: '300' } })
  fireEvent.keyDown(input, { key: 'Enter' })
  expect(JSON.parse(onChange.mock.lastCall?.[0])).toEqual([100, 300, 500])
  fireEvent.click(screen.getByRole('button', { name: 'Remove $100' }))
  expect(JSON.parse(onChange.mock.lastCall?.[0])).toEqual([500])
})
