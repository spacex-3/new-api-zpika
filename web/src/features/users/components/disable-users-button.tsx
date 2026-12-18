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
import { UserX } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Button } from '@/components/ui/button'
import { handleServerError } from '@/lib/handle-server-error'
import { AuthOperationError } from '@/lib/secure-verification'

import { disableUsers, previewDisableUsers } from '../api'
import type { MailAudience } from '../bulk-api'
import { getUserRoleOptions, getUserStatusOptions } from '../constants'
import { useUsers } from './users-provider'

type Preview = { audience: MailAudience; digest: string; count: number }
export function DisableUsersButton({
  audience,
  disabled,
  onSuccess,
}: {
  audience: MailAudience
  disabled?: boolean
  onSuccess: () => void
}) {
  const { t } = useTranslation()
  const { triggerRefresh, requestVerification, verificationActive } = useUsers()
  const [busy, setBusy] = useState(false)
  const [preview, setPreview] = useState<Preview | null>(null)
  const label =
    audience.mode === 'selected'
      ? t('Disable')
      : t('Disable all filtered users')
  const scope = preview?.audience
  const summary =
    scope?.mode === 'filtered'
      ? [
          t('All matching pages'),
          scope.group && `${t('User Group')} · ${scope.group}`,
          scope.keyword && `${t('Search')} · ${scope.keyword}`,
          getUserRoleOptions(t).find((o) => o.value === String(scope.role))
            ?.label,
          getUserStatusOptions(t).find((o) => o.value === String(scope.status))
            ?.label,
        ]
          .filter(Boolean)
          .join(' / ')
      : t('Selected users')
  async function prepare() {
    setBusy(true)
    try {
      const result = await previewDisableUsers(audience)
      if (!result.count) {
        toast.info(t('No active regular users match.'))
        return
      }
      setPreview({ ...result, audience })
    } catch (error) {
      handleServerError(error)
    } finally {
      setBusy(false)
    }
  }
  async function confirm() {
    if (!preview || busy) return
    const { audience, digest, count } = preview
    setPreview(null)
    setBusy(true)
    try {
      const proof = await requestVerification({
        scope: 'admin.user.manage',
        context: { action: 'batch_disable', digest },
        title: t('Disable {{number}} users?', { number: count }),
        description: summary,
      })
      if (!proof) return
      const result = await disableUsers(audience, digest, proof.proof_token)
      onSuccess()
      triggerRefresh()
      toast.success(t('Disabled {{number}} users.', { number: result.count }))
      if (result.sync_failed) {
        toast.warning(
          t('Session or cache refresh failed for {{number}} users.', {
            number: result.sync_failed,
          })
        )
      }
    } catch (error) {
      triggerRefresh()
      handleServerError(AuthOperationError.from(error))
    } finally {
      setBusy(false)
    }
  }
  return (
    <>
      <Button
        size='sm'
        variant='outline'
        className='text-destructive hover:text-destructive'
        disabled={disabled || busy || verificationActive}
        onClick={prepare}
      >
        <UserX aria-hidden />
        {label}
      </Button>
      {preview && (
        <ConfirmDialog
          open
          onOpenChange={(open) => {
            if (!open) setPreview(null)
          }}
          title={t('Disable {{number}} users?', { number: preview.count })}
          desc={
            <div className='space-y-2'>
              <p className='text-foreground break-words'>{summary}</p>
              <p>
                {t(
                  'Only active regular accounts will be disabled and signed out. Administrators are excluded.'
                )}
              </p>
            </div>
          }
          destructive
          confirmText={t('Disable')}
          handleConfirm={confirm}
        />
      )}
    </>
  )
}
