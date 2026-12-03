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
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'

import type { LogOtherData } from '../../types'
import { DetailRow, DetailSection } from './log-detail-layout'

export function ErrorDetails(props: {
  content: string
  other: LogOtherData | null
}) {
  const { t } = useTranslation()
  const upstream = props.other?.admin_info?.upstream_error ?? props.other
  const userContent = props.other?.admin_info?.user_content
  const hasUserContent =
    typeof userContent === 'string' && userContent.trim() !== ''
  let downstream = t('Unmodified')
  if (hasUserContent && userContent !== props.content) {
    downstream = userContent
  } else if (!hasUserContent && props.other?.admin_info?.upstream_error) {
    downstream = t('Not recorded')
  }

  return (
    <div className='space-y-3'>
      {[
        {
          label: t('Upstream error'),
          content: props.content || t('Not recorded'),
          metadata: upstream,
        },
        {
          label: t('Downstream error'),
          content: downstream,
          metadata: props.other,
        },
      ].map((section) => (
        <section key={section.label} aria-label={section.label}>
          <DetailSection label={section.label}>
            {section.metadata?.status_code != null && (
              <DetailRow
                label={t('HTTP status code')}
                value={section.metadata.status_code}
                mono
              />
            )}
            {section.metadata?.error_code && (
              <DetailRow
                label={t('Error code')}
                value={section.metadata.error_code}
                mono
              />
            )}
            {section.metadata?.error_type && (
              <DetailRow
                label={t('Error type')}
                value={section.metadata.error_type}
                mono
              />
            )}
            <div className='relative min-w-0'>
              <CopyButton
                value={section.content}
                className='absolute top-0 right-0 size-5'
                iconClassName='size-3'
              />
              <p className='min-w-0 pr-7 text-xs leading-relaxed break-all whitespace-pre-wrap sm:wrap-break-word'>
                {section.content}
              </p>
            </div>
          </DetailSection>
        </section>
      ))}
      <p className='text-muted-foreground text-xs'>
        {t(
          'This shows the recorded error mapping for this attempt, not proof of delivery to the client. A retry may succeed. Unmodified means no alternate client message was recorded.'
        )}
      </p>
    </div>
  )
}
