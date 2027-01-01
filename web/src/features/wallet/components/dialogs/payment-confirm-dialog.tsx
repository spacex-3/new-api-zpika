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
import { Info, Loader2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

import { Alert, AlertDescription } from '@/components/ui/alert'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { formatLocalCurrencyAmount } from '@/lib/currency'

import { DEFAULT_DISCOUNT_RATE } from '../../constants'
import { formatCurrency, getPaymentIcon, invoiceLabel } from '../../lib'
import type {
  PaymentMethod,
  EpayConfirmation,
  EpayInvoiceTerms,
} from '../../types'

const recipientEmail = z.string().email().max(254)

interface PaymentConfirmDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onConfirm: (confirmation: EpayConfirmation) => void
  invoiceTerms?: EpayInvoiceTerms | null
  invoiceNotice?: string
  tiered?: boolean
  topupAmount: number
  paymentAmount: number
  paymentMethod: PaymentMethod | undefined
  calculating: boolean
  processing: boolean
  discountRate?: number
  usdExchangeRate?: number
}

export function PaymentConfirmDialog({
  open,
  onOpenChange,
  onConfirm,
  invoiceTerms,
  invoiceNotice,
  tiered,
  topupAmount,
  paymentAmount,
  paymentMethod,
  calculating,
  processing,
  discountRate = DEFAULT_DISCOUNT_RATE,
  usdExchangeRate = 1,
}: PaymentConfirmDialogProps) {
  const { t } = useTranslation()
  const [requested, setRequested] = useState(false)
  const [company, setCompany] = useState('')
  const [taxId, setTaxId] = useState('')
  const [email, setEmail] = useState('')
  const validEmail = recipientEmail.safeParse(email.trim()).success
  const invoice =
    invoiceTerms && requested
      ? {
          terms: invoiceTerms,
          company: company.trim(),
          tax_id: taxId.trim().toUpperCase(),
          email: email.trim(),
        }
      : undefined
  const invalidInvoice =
    invoice &&
    (!invoice.company ||
      !/^[A-Z0-9]{15,20}$/.test(invoice.tax_id) ||
      !validEmail)
  const cents = Math.round(paymentAmount * 100)
  const fee = invoice ? Math.round((cents * invoice.terms.fee_bps) / 10000) : 0
  const total = invoice ? (cents + fee) / 100 : paymentAmount
  const hasDiscount = discountRate > 0 && discountRate < 1 && paymentAmount > 0
  const originalAmount = hasDiscount ? paymentAmount / discountRate : 0
  const discountAmount = hasDiscount ? originalAmount - paymentAmount : 0

  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent className='max-h-[90dvh] overflow-y-auto max-sm:w-[calc(100vw-1.5rem)] sm:max-w-md'>
        <AlertDialogHeader>
          <AlertDialogTitle className='text-xl font-semibold'>
            {t('Confirm Payment')}
          </AlertDialogTitle>
          <AlertDialogDescription>
            {t('Review your payment details')}
          </AlertDialogDescription>
        </AlertDialogHeader>

        <div className='space-y-3 py-3 sm:space-y-4 sm:py-4'>
          <div className='flex items-center justify-between'>
            <span className='text-muted-foreground text-sm'>
              {t('Topup Amount')}
            </span>
            <span className='text-lg font-semibold'>
              {tiered
                ? `$${formatCurrency(topupAmount)}`
                : formatLocalCurrencyAmount(topupAmount * usdExchangeRate, {
                    digitsLarge: 2,
                    digitsSmall: 2,
                    abbreviate: false,
                  })}
            </span>
          </div>

          <div className='flex items-center justify-between'>
            <span className='text-muted-foreground text-sm'>
              {t('You Pay')}
            </span>
            {calculating ? (
              <Skeleton className='h-6 w-24' />
            ) : (
              <div className='flex items-baseline gap-2'>
                <span className='text-2xl font-semibold'>
                  {(invoiceTerms || tiered) && '¥'}
                  {formatCurrency(total)}
                </span>
                {hasDiscount && (
                  <span className='text-muted-foreground text-sm line-through'>
                    {tiered && '¥'}
                    {formatCurrency(originalAmount)}
                  </span>
                )}
              </div>
            )}
          </div>

          {hasDiscount && !calculating && !invoice && (
            <div className='bg-muted/50 rounded-lg p-3'>
              <div className='flex items-center justify-between text-sm'>
                <span className='text-muted-foreground'>{t('You save')}</span>
                <span className='font-semibold text-green-600'>
                  {tiered && '¥'}
                  {formatCurrency(discountAmount)}
                </span>
              </div>
            </div>
          )}

          {invoiceTerms && (
            <div className='space-y-3 rounded-lg border p-3'>
              <Label htmlFor='invoice-request'>
                <Checkbox
                  id='invoice-request'
                  disabled={processing}
                  checked={requested}
                  onCheckedChange={setRequested}
                />
                <span className='grid gap-1 leading-snug'>
                  {t('Request invoice')}
                  <span className='text-muted-foreground font-normal'>
                    {invoiceLabel(invoiceTerms, t)}
                  </span>
                </span>
              </Label>
              {invoice && (
                <>
                  {invoiceNotice?.trim() && (
                    <Alert className='bg-muted/50'>
                      <Info />
                      <AlertDescription className='text-foreground wrap-anywhere whitespace-pre-wrap'>
                        {invoiceNotice}
                      </AlertDescription>
                    </Alert>
                  )}
                  <div className='text-muted-foreground text-sm'>
                    {t(
                      'After discount: ¥{{base}} · Extra fee: ¥{{fee}} (not credited)',
                      {
                        base: formatCurrency(paymentAmount),
                        fee: formatCurrency(fee / 100),
                      }
                    )}
                  </div>
                  <Label required htmlFor='invoice-company'>
                    {t('Company name')}
                  </Label>
                  <Input
                    id='invoice-company'
                    required
                    maxLength={128}
                    value={company}
                    onChange={(event) => setCompany(event.target.value)}
                    autoComplete='off'
                    disabled={processing}
                  />
                  <Label required htmlFor='invoice-tax'>
                    {t('Taxpayer ID')}
                  </Label>
                  <Input
                    id='invoice-tax'
                    required
                    maxLength={20}
                    value={taxId}
                    onChange={(event) => setTaxId(event.target.value)}
                    autoComplete='off'
                    disabled={processing}
                    aria-describedby='invoice-format'
                  />
                  <p
                    id='invoice-format'
                    className='text-muted-foreground text-xs'
                  >
                    {t('15–20 letters or digits')}
                  </p>
                  <Label required htmlFor='invoice-email'>
                    {t('Invoice recipient email')}
                  </Label>
                  <Input
                    type='email'
                    id='invoice-email'
                    required
                    maxLength={254}
                    value={email}
                    autoComplete='email'
                    onChange={(event) => setEmail(event.target.value)}
                    disabled={processing}
                    aria-invalid={!!email && !validEmail}
                    aria-describedby={
                      email && !validEmail ? 'invoice-email-error' : undefined
                    }
                  />
                  {email && !validEmail && (
                    <p
                      id='invoice-email-error'
                      className='text-destructive text-xs'
                    >
                      {t('Please enter a valid email address')}
                    </p>
                  )}
                </>
              )}
            </div>
          )}
          <div className='border-t pt-4'>
            <div className='flex items-center justify-between'>
              <span className='text-muted-foreground text-sm'>
                {t('Payment Method')}
              </span>
              <div className='flex items-center gap-2'>
                {getPaymentIcon(
                  paymentMethod?.type,
                  'h-4 w-4',
                  paymentMethod?.icon,
                  paymentMethod?.name
                )}
                <span className='font-medium'>{paymentMethod?.name}</span>
              </div>
            </div>
          </div>
        </div>

        <AlertDialogFooter className='grid grid-cols-2 gap-2 sm:flex'>
          <AlertDialogCancel disabled={processing}>
            {t('Cancel')}
          </AlertDialogCancel>
          <AlertDialogAction
            onClick={() =>
              onConfirm({
                expected_money: total.toFixed(2),
                ...(invoice ? { invoice } : {}),
              })
            }
            disabled={
              processing || calculating || !(total > 0) || invalidInvoice
            }
          >
            {processing && <Loader2 className='mr-2 h-4 w-4 animate-spin' />}
            {t('Confirm Payment')}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
