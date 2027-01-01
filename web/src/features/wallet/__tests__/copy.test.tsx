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
import { act, render, screen, fireEvent } from '@testing-library/react'
import { createInstance } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { beforeEach, expect, it, vi } from 'vitest'

import { BillingHistoryDialog } from '@/features/wallet/components/dialogs/billing-history-dialog'
import en from '@/i18n/locales/en.json'
import zh from '@/i18n/locales/zh.json'
import { api } from '@/lib/api'

import { PaymentConfirmDialog } from '../components/dialogs/payment-confirm-dialog'
import { EpayDiscounts } from '../components/epay-discounts'
import { RechargeFormCard } from '../components/recharge-form-card'
import { epayBand } from '../lib'

const i18n = createInstance()

beforeEach(async () => {
  await i18n.use(initReactI18next).init({
    lng: 'zh',
    fallbackLng: false,
    nsSeparator: false,
    resources: { en, zh },
    interpolation: { escapeValue: false },
  })
})

it('uses whole USD thresholds including amounts formerly in gaps', () => {
  const bands = [
    { min: 7, max: 71, rate: 0.16, threshold: 7 },
    { min: 72, max: 249, rate: 0.14, threshold: 72 },
  ]
  expect(
    [6, 7, 70, 71, 72, 215, 249].map((amount) => epayBand(bands, amount)?.rate)
  ).toEqual([undefined, 0.16, 0.16, 0.16, 0.14, 0.14, 0.14])
})

it('shows collapsible USD tiers, marks the current one and updates the translated label', async () => {
  render(
    <I18nextProvider i18n={i18n}>
      <RechargeFormCard
        topupInfo={{
          enable_online_topup: true,
          enable_stripe_topup: false,
          pay_methods: [{ type: 'alipay', name: 'Alipay' }],
          min_topup: 7,
          stripe_min_topup: 1,
          amount_options: [10, 100],
          discount: {},
          epay_price: 1,
          epay_display_groups: [
            { name: 'demo', ratio: 2 },
            { name: 'standard', ratio: 3 },
          ],
          epay_bands: [
            { min: 7, max: 71, threshold: 7, rate: 0.16 },
            { min: 72, max: 19999, threshold: 72, rate: 0.14 },
            { min: 20000, max: 100000, threshold: 20000, rate: 0.1 },
          ],
        }}
        presetAmounts={[
          { value: 10, discount: 0.16 },
          { value: 100, discount: 0.14 },
        ]}
        selectedPreset={null}
        topupAmount={70}
        paymentAmount={11.2}
        tierDiscount={0.16}
        calculating={false}
        paymentLoading={null}
        redemptionCode=''
        redeeming={false}
        onSelectPreset={vi.fn()}
        onTopupAmountChange={vi.fn()}
        onPaymentMethodSelect={vi.fn()}
        onRedemptionCodeChange={vi.fn()}
        onRedeem={vi.fn()}
      />
    </I18nextProvider>
  )
  const toggle = screen.getByRole('button', { name: '充值优惠规则' })
  expect(toggle).toHaveAttribute('aria-expanded', 'true')
  const active = screen.getByRole('listitem', { current: true })
  expect(active).toHaveTextContent('$7 – $71')
  expect(active).toHaveTextContent('1.00:6.25')
  expect(active).toHaveTextContent('0.32×')
  expect(screen.getByText('1.00:10.00')).toBeVisible()
  expect(screen.getByText('1.00:7.14')).toBeVisible()
  expect(active).toHaveTextContent('优惠 84%')
  expect(screen.getByRole('button', { name: 'Alipay' })).toBeEnabled()
  fireEvent.click(toggle)
  expect(toggle).toHaveAttribute('aria-expanded', 'false')
  fireEvent.click(toggle)
  await act(() => i18n.changeLanguage('en'))
  expect(
    screen.getByRole('button', { name: 'Top-up discounts' })
  ).toHaveAttribute('aria-expanded', 'true')
  expect(screen.getByRole('listitem', { current: true })).toHaveTextContent(
    '84% OFF'
  )
  for (const [language, upper] of [
    ['zhCN', '19,999'],
    ['zhTW', '19,999'],
    ['fr', '19 999'],
    ['ru', '19 999'],
    ['ja', '19,999'],
    ['vi', '19.999'],
    ['en', '19,999'],
    ['invalid_locale', '19,999'],
  ]) {
    await act(() => i18n.changeLanguage(language))
    expect(screen.getAllByRole('listitem')[1]).toHaveTextContent(
      `$72 – $${upper}`
    )
    const comma = ['fr', 'ru', 'vi'].includes(language)
    expect(screen.getByText(comma ? '¥0,32' : '¥0.32')).toBeVisible()
    expect(screen.getByText(comma ? '$3,13' : '$3.13')).toBeVisible()
  }
})

it('updates both API estimates with the tier and group rate and hides unavailable conversions', () => {
  const bands = [
    { min: 10, max: 71, threshold: 10, rate: 0.16 },
    { min: 72, max: 249, threshold: 72, rate: 0.14 },
  ]
  const panel = (index: number, ratio?: number) => (
    <I18nextProvider i18n={i18n}>
      <EpayDiscounts
        bands={bands}
        current={bands[index]}
        groups={ratio === undefined ? [] : [{ name: 'demo', ratio }]}
      />
    </I18nextProvider>
  )
  const { rerender } = render(panel(1, 2))
  expect(screen.getByText('¥0.28')).toBeVisible()
  expect(screen.getByText('$3.57')).toBeVisible()
  rerender(panel(0, 2))
  expect(screen.getByText('$3.13')).toBeVisible()
  rerender(panel(0, 1.125))
  expect(screen.getByText('¥0.18')).toBeVisible()
  expect(screen.getByText('$5.56')).toBeVisible()
  rerender(panel(1, 1.25))
  expect(screen.getByText('¥0.175')).toBeVisible()
  expect(screen.getByText('$5.71')).toBeVisible()
  for (const state of [panel(1, 0), panel(1), panel(-1, 2)]) {
    rerender(state)
    expect(screen.queryByText(/API 额度/)).not.toBeInTheDocument()
  }
})

it('requires invoice fields and confirms the fee without changing the credited amount', async () => {
  await act(() => i18n.changeLanguage('en'))
  const confirm = vi.fn()
  render(
    <I18nextProvider i18n={i18n}>
      <PaymentConfirmDialog
        open
        onOpenChange={vi.fn()}
        onConfirm={confirm}
        topupAmount={50}
        paymentAmount={8}
        paymentMethod={{ type: 'alipay', name: 'Alipay' }}
        processing={false}
        calculating={false}
        discountRate={0.16}
        invoiceTerms={{ kind: 'special', fee_bps: 325 }}
        invoiceNotice='Contact support <b>before payment</b>'
      />
    </I18nextProvider>
  )
  const checkbox = await screen.findByRole('checkbox')
  expect(checkbox).not.toBeChecked()
  expect(screen.queryByText(/Contact support/)).toBeNull()
  fireEvent.click(checkbox)
  expect(
    screen.getByText('Contact support <b>before payment</b>')
  ).toBeVisible()
  const button = screen.getByRole('button', { name: 'Confirm Payment' })
  expect(button).toBeDisabled()
  expect(screen.getByText(/8\.26/)).toBeVisible()
  expect(screen.getByText(/Special VAT invoice/i)).toHaveTextContent('3.25%')
  fireEvent.change(screen.getByLabelText(/Company name/), {
    target: { value: ' Example ' },
  })
  expect(button).toBeDisabled()
  fireEvent.change(screen.getByLabelText(/Taxpayer ID/), {
    target: { value: '123456789012345abc' },
  })
  expect(button).toBeDisabled()
  const email = screen.getByLabelText(/Invoice recipient email/)
  fireEvent.change(email, { target: { value: 'invalid@' } })
  expect(button).toBeDisabled()
  fireEvent.change(email, { target: { value: 'billing@example.com' } })
  expect(button).toBeEnabled()
  fireEvent.click(button)
  expect(confirm).toHaveBeenCalledWith({
    expected_money: '8.26',
    invoice: {
      terms: { kind: 'special', fee_bps: 325 },
      company: 'Example',
      tax_id: '123456789012345ABC',
      email: 'billing@example.com',
    },
  })
  fireEvent.click(checkbox)
  expect(screen.queryByText(/Contact support/)).toBeNull()
  fireEvent.click(button)
  expect(confirm).toHaveBeenLastCalledWith({ expected_money: '8.00' })
})

it('translates billing history statuses and updates them when the language changes', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        total: 3,
        items: ['success', 'pending', 'expired'].map((status, id) => ({
          id,
          status,
          amount: 10,
          money: 10,
          trade_no: `order-${id}`,
          invoice_ready: status === 'success',
          invoice_expires_at: Math.floor(Date.now() / 1000) + 86400,
          payment_method: 'stripe',
          create_time: Math.floor(Date.now() / 1000),
        })),
      },
    },
  })
  render(
    <I18nextProvider i18n={i18n}>
      <BillingHistoryDialog open onOpenChange={vi.fn()} />
    </I18nextProvider>
  )
  await screen.findByText('order-0')
  expect(screen.getByRole('button', { name: '下载发票 PDF' })).toBeVisible()
  expect(screen.queryByText('上传发票 PDF')).toBeNull()
  for (const label of ['成功', '待确认', '已过期']) {
    expect(screen.getByText(label)).toBeVisible()
  }
  await act(() => i18n.changeLanguage('en'))
  for (const label of ['Success', 'Pending', 'Expired']) {
    expect(screen.getByText(label)).toBeVisible()
  }
})

it.each([
  { priceRatio: 7.3, paid: '584', saved: '146', full: '146' },
  { priceRatio: 0.000123, paid: '0.0098', saved: '0.0025', full: '0.0025' },
])(
  'translates recharge presets and minimum amount without changing precision at price ratio $priceRatio',
  async ({ priceRatio, paid, saved, full }) => {
    render(
      <I18nextProvider i18n={i18n}>
        <RechargeFormCard
          topupInfo={{
            enable_online_topup: true,
            enable_stripe_topup: false,
            pay_methods: [],
            min_topup: 1,
            stripe_min_topup: 1,
            amount_options: [100, 20],
            discount: {},
          }}
          presetAmounts={[{ value: 100, discount: 0.8 }, { value: 20 }]}
          selectedPreset={null}
          topupAmount={1}
          paymentAmount={priceRatio}
          priceRatio={priceRatio}
          calculating={false}
          paymentLoading={null}
          redemptionCode=''
          redeeming={false}
          onSelectPreset={vi.fn()}
          onTopupAmountChange={vi.fn()}
          onPaymentMethodSelect={vi.fn()}
          onRedemptionCodeChange={vi.fn()}
          onRedeem={vi.fn()}
        />
      </I18nextProvider>
    )
    expect(screen.getByRole('button', { name: /^100 / })).toHaveTextContent(
      `优惠 20%支付 ${paid} • 节省 ${saved}`
    )
    expect(screen.getByRole('button', { name: /^20 / })).toHaveTextContent(
      `支付 ${full}`
    )
    expect(screen.getByPlaceholderText('最低 1')).toBeVisible()
    await act(() => i18n.changeLanguage('en'))
    expect(screen.getByRole('button', { name: /^100 / })).toHaveTextContent(
      `20% OFFPay ${paid} • Save ${saved}`
    )
    expect(screen.getByRole('button', { name: /^20 / })).toHaveTextContent(
      `Pay ${full}`
    )
    expect(screen.getByPlaceholderText('Minimum 1')).toBeVisible()
  }
)
