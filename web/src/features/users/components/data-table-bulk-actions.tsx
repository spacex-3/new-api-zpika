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
import type { Table } from '@tanstack/react-table'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { DataTableBulkActions as BulkActionsToolbar } from '@/components/data-table'
import { Button } from '@/components/ui/button'

import type { User } from '../types'
import { DisableUsersButton } from './disable-users-button'
import { UserGroupDialog } from './user-group-dialog'
import { UserMailDialog } from './user-mail-dialog'
import { useUsers } from './users-provider'

export function DataTableBulkActions(props: { table: Table<User> }) {
  const { t } = useTranslation()
  const { triggerRefresh } = useUsers()
  const [action, setAction] = useState<{
    mode: 'group' | 'email'
    ids: number[]
  } | null>(null)
  const ids = Object.entries(props.table.getState().rowSelection)
    .filter(([, selected]) => selected)
    .map(([id]) => Number(id))
  return (
    <>
      <BulkActionsToolbar
        table={props.table}
        entityName={t('User')}
        selectedCount={ids.length}
      >
        <Button
          size='sm'
          variant='outline'
          disabled={ids.length > 100}
          onClick={() => setAction({ mode: 'group', ids })}
        >
          {t('Assign group')}
        </Button>
        <Button
          size='sm'
          variant='outline'
          onClick={() => setAction({ mode: 'email', ids })}
        >
          {t('Email notification')}
        </Button>
        <DisableUsersButton
          audience={{ mode: 'selected', ids }}
          onSuccess={() => props.table.resetRowSelection()}
        />
      </BulkActionsToolbar>
      {action?.mode === 'group' && (
        <UserGroupDialog
          ids={action.ids}
          onClose={() => setAction(null)}
          onSuccess={() => {
            props.table.resetRowSelection()
            triggerRefresh()
          }}
        />
      )}
      {action?.mode === 'email' && (
        <UserMailDialog
          audience={{ mode: 'selected', ids: action.ids }}
          onClose={() => setAction(null)}
        />
      )}
    </>
  )
}
