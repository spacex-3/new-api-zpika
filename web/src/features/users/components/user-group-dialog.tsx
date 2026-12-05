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
import { useMutation, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Field, FieldLabel } from '@/components/ui/field'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { requireServerSuccess } from '@/lib/server-error-message'

import { getGroups } from '../api'
import { batchUserGroup } from '../bulk-api'

export function UserGroupDialog(props: {
  ids: number[]
  onClose: () => void
  onSuccess: () => void
}) {
  const { t } = useTranslation()
  const [group, setGroup] = useState('')
  const [confirm, setConfirm] = useState(false)
  const groups = useQuery({
    queryKey: ['groups'],
    queryFn: async () => requireServerSuccess(await getGroups()),
  })
  const mutation = useMutation({
    mutationFn: () => batchUserGroup(props.ids, group),
    onSuccess: () => {
      setConfirm(false)
      props.onSuccess()
    },
  })
  return (
    <>
      <Dialog
        open
        onOpenChange={(open) => {
          if (!open && !mutation.isPending) props.onClose()
        }}
        title={t('Assign group')}
        description={t('Selected users: {{count}}', {
          count: props.ids.length,
        })}
      >
        <div className='space-y-4'>
          <Field>
            <FieldLabel htmlFor='batch-user-group'>
              {t('User Group')}
            </FieldLabel>
            <NativeSelect
              id='batch-user-group'
              value={group}
              onChange={(event) => setGroup(event.target.value)}
              disabled={mutation.isPending || !!mutation.data}
            >
              <NativeSelectOption value=''>
                {t('Select Group')}
              </NativeSelectOption>
              {(groups.data?.data ?? []).map((name) => (
                <NativeSelectOption key={name} value={name}>
                  {name}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </Field>
          <p className='text-muted-foreground text-sm'>
            {t('Group changes sign users out. At most 100 users per batch.')}
          </p>
          {mutation.data ? (
            <div role='status' className='max-h-64 overflow-auto text-sm'>
              {mutation.data.map((result) => (
                <p key={result.id}>
                  #{result.id}: {t(groupResultLabel(result.status))}
                </p>
              ))}
            </div>
          ) : (
            <Button
              disabled={!group || props.ids.length > 100 || mutation.isPending}
              onClick={() => setConfirm(true)}
            >
              {t('Assign group')}
            </Button>
          )}
        </div>
      </Dialog>
      <ConfirmDialog
        open={confirm}
        onOpenChange={setConfirm}
        title={t('Assign group')}
        desc={t('Assign {{count}} users to {{group}}?', {
          count: props.ids.length,
          group,
        })}
        isLoading={mutation.isPending}
        handleConfirm={() => mutation.mutate()}
      />
    </>
  )
}
function groupResultLabel(status: string): string {
  switch (status) {
    case 'updated':
      return 'Updated'
    case 'unchanged':
      return 'Unmodified'
    case 'updated_sync_failed':
      return 'Group saved; session or cache synchronization failed'
    default:
      return 'Failed'
  }
}
