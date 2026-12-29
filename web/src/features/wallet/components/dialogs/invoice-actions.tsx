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
import { Download, Mail, Paperclip, Upload } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { api } from '@/lib/api'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

import { formatTimestamp } from '../../lib/billing'
import type { InvoiceDelivery, TopupRecord } from '../../types'

interface Preview {
  to: string
  cc: string
  subject: string
  html: string
  revision: string
  delivery: InvoiceDelivery
}

interface InvoiceActionsProps {
  record: TopupRecord
  admin: boolean
  refresh: () => void
}

export function InvoiceActions({
  record,
  admin,
  refresh,
}: InvoiceActionsProps) {
  const { t } = useTranslation()
  const [busy, setBusy] = useState(false)
  const [preview, setPreview] = useState<Preview>()
  const [checked, setChecked] = useState(false)
  const [open, setOpen] = useState(false)
  const base = `/api/user/topup/invoice/${record.id}`
  const delivery = preview?.delivery ?? record.invoice_delivery
  const resend = Boolean(delivery?.sent_at || delivery?.status === 'uncertain')
  // Customer history only lists orders created within the last 30 days.
  const customerExpiry =
    record.invoice_expires_at &&
    Math.min(record.invoice_expires_at, record.create_time + 30 * 86400)
  const expires = admin ? delivery?.expires_at : customerExpiry
  const expired =
    delivery?.status === 'expired' || (expires && expires <= Date.now() / 1000)
  const failure = t('Invoice PDF unavailable. Refresh the order.')
  const unknown = t('Delivery uncertain. Check sent mail before resending.')
  const expiry = expires && (
    <span className='text-muted-foreground text-xs'>
      {t('PDF available until {{date}}', { date: formatTimestamp(expires) })}
    </span>
  )

  async function viewPdf() {
    setBusy(true)
    try {
      const { data } = await api.get<Blob>(`${base}/pdf`, {
        responseType: 'blob',
        disableDuplicate: true,
        params: admin ? { digest: delivery?.digest } : undefined,
      })
      if (data.type !== 'application/pdf') throw new Error(failure)
      const url = URL.createObjectURL(data)
      const link = document.createElement('a')
      link.href = url
      if (admin) {
        link.target = '_blank'
        link.rel = 'noopener noreferrer'
      } else link.download = `invoice-${record.id}.pdf`
      link.click()
      window.setTimeout(() => URL.revokeObjectURL(url), 60000)
    } catch (error) {
      handleServerError(error, failure)
    } finally {
      setBusy(false)
    }
  }

  async function review(file?: File) {
    if (!file && !delivery) {
      setOpen(true)
      return
    }
    if (
      file &&
      (file.size > 5 * 1024 * 1024 || !file.name.toLowerCase().endsWith('.pdf'))
    ) {
      toast.error(t('Choose a valid PDF up to 5 MB'))
      return
    }
    setBusy(true)
    setChecked(false)
    setPreview(undefined)
    try {
      if (file) {
        requireServerSuccess(
          (
            await api.post(`${base}/pdf`, file, {
              headers: { 'Content-Type': 'application/pdf' },
            })
          ).data
        )
      }
      const result = await api.get<{ success: boolean; data: Preview }>(
        `${base}/preview`,
        { disableDuplicate: true }
      )
      setPreview(requireServerSuccess(result.data).data)
      setOpen(true)
    } catch (error) {
      handleServerError(error, failure)
      setOpen(false)
      refresh()
    } finally {
      setBusy(false)
    }
  }

  async function send() {
    if (busy || !checked || !preview) return
    setBusy(true)
    try {
      const response = await api.post(`${base}/send`, {
        revision: preview.revision,
        resend,
      })
      const { status } = requireServerSuccess(response.data)
        .data as InvoiceDelivery
      if (status === 'sent') {
        toast.success(t('Invoice email accepted with PDF attachment'))
      } else {
        toast.error(
          status === 'uncertain'
            ? unknown
            : t('Invoice email failed. Please retry.')
        )
      }
    } catch (error) {
      handleServerError(error, unknown)
    } finally {
      setBusy(false)
      setOpen(false)
      refresh()
    }
  }

  if (expired) {
    return admin ? (
      <p className='text-muted-foreground mt-3 text-xs'>
        {delivery?.sent_at && (
          <>
            {t('Sent')} · {formatTimestamp(delivery.sent_at)} ·{' '}
          </>
        )}
        PDF · {t('Expired')}
      </p>
    ) : null
  }
  if (!admin) {
    return (
      <div className='mt-3 flex flex-wrap items-center gap-2'>
        <Button variant='outline' size='sm' disabled={busy} onClick={viewPdf}>
          <Download />
          {t('Download invoice PDF')}
        </Button>
        {expiry}
      </div>
    )
  }
  const title = delivery ? t('Preview invoice email') : t('Upload invoice PDF')
  const sendLabel = resend ? t('Resend with PDF') : t('Send with PDF')
  let warning
  if (delivery?.status === 'uncertain') warning = unknown
  if (delivery?.status === 'failed') {
    warning = t('Invoice email failed. Please retry.')
  }
  return (
    <>
      <div className='mt-3 flex flex-wrap items-center gap-2'>
        <Button
          size='sm'
          variant={delivery?.sent_at ? 'outline' : 'default'}
          disabled={busy}
          onClick={() => review()}
        >
          {delivery ? <Mail /> : <Upload />}
          {title}
        </Button>
        {delivery?.sent_at && (
          <span className='text-xs'>
            {t('Sent')} · {formatTimestamp(delivery.sent_at)}
          </span>
        )}
        {warning && <span className='text-destructive text-xs'>{warning}</span>}
      </div>
      <Dialog
        open={open}
        onOpenChange={(value) => {
          if (!value && !busy) {
            setOpen(false)
            if (preview) refresh()
          }
        }}
        title={title}
        description={record.trade_no}
        bodyClassName='space-y-3 text-sm wrap-anywhere'
        showCloseButton={!busy}
        footer={
          preview && (
            <Button disabled={busy || !checked} onClick={send}>
              <Mail />
              {busy ? t('Sending') : sendLabel}
            </Button>
          )
        }
      >
        {preview ? (
          <>
            <div className='grid grid-cols-[auto_1fr] gap-x-4 gap-y-1'>
              <span className='text-muted-foreground'>{t('Recipient')}</span>
              <span>{preview.to}</span>
              {preview.cc && (
                <>
                  <span className='text-muted-foreground'>{t('Cc')}</span>
                  <span>{preview.cc}</span>
                </>
              )}
              <span className='text-muted-foreground'>{t('Subject')}</span>
              <span className='font-medium'>{preview.subject}</span>
            </div>
            <div className='flex flex-wrap items-center gap-2'>
              <Button
                variant='outline'
                size='sm'
                disabled={busy}
                onClick={viewPdf}
              >
                <Paperclip />
                {t('Preview PDF')} · invoice.pdf
              </Button>
              {expiry}
            </div>
            <iframe
              sandbox=''
              title={t('Preview invoice email')}
              srcDoc={preview.html}
              className='h-[min(42vh,390px)] w-full rounded-lg border bg-white'
            />
            {warning && <p className='text-destructive'>{warning}</p>}
          </>
        ) : (
          <div className='space-y-1'>
            <p className='font-medium'>
              {record.invoice?.company} · ¥{record.money.toFixed(2)}
            </p>
            <p>
              {record.invoice?.tax_id} · {record.invoice?.email}
            </p>
            <p className='text-muted-foreground'>
              {t(
                'Upload only. Confirm sending after preview. PDFs expire after 30 days.'
              )}
            </p>
          </div>
        )}
        {!resend && (
          <Label className='flex flex-wrap gap-2'>
            {preview ? t('Replace PDF') : t('Upload invoice PDF')} · ≤ 5 MB
            <Input
              type='file'
              accept='application/pdf,.pdf'
              disabled={busy}
              onChange={(e) => {
                const file = e.target.files?.[0]
                e.target.value = ''
                if (file) void review(file)
              }}
            />
          </Label>
        )}
        {preview && (
          <Label className='flex items-start gap-2 leading-5'>
            <Checkbox
              checked={checked}
              disabled={busy}
              onCheckedChange={(value) => setChecked(value === true)}
            />
            {t('I checked the PDF, amount and recipients.')}
          </Label>
        )}
      </Dialog>
    </>
  )
}
