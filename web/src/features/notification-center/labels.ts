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
import type { TFunction } from 'i18next'

// Explicit keys keep the API-driven catalogue discoverable by i18n tooling.
export function eventLabels(t: TFunction): Record<string, string> {
  return {
    'recharge.received': t('Recharge received'),
    'balance.adjusted': t('Administrator balance adjustment'),
    'channel.errors': t('Frequent channel errors'),
    'channel.disabled': t('Channel automatically disabled'),
    'channel.restored': t('Channel automatically restored'),
    'user.created': t('User registered or created'),
    'user.changed': t('User status, role or deletion changed'),
    'redemption.used': t('Redemption code used'),
    'subscription.purchased': t('Subscription purchased'),
    'subscription.renewed': t('Subscription expiry extended'),
    'subscription.expired': t('Subscription expired'),
    'channel.changed': t('Channel created, modified or deleted'),
    'settings.changed': t('System setting changed'),
    'balance.low': t('Selected user balance below threshold'),
  }
}

export function fieldLabels(t: TFunction): Record<string, string> {
  return {
    customer_id: t('User ID'),
    customer_name: t('Name'),
    email: t('Email'),
    order_id: t('Order ID'),
    source: t('Payment provider'),
    amount_rmb: t('This recharge (RMB)'),
    balance_added: t('Balance added'),
    remaining_balance: t('Remaining balance'),
    today_total_rmb: t('Site recharges today (RMB, Beijing)'),
    customer_today_rmb: t('Customer recharges today (RMB, Beijing)'),
    customer_total_rmb: t('Customer lifetime recharges (RMB)'),
    channel_id: t('Channel ID'),
    channel_name: t('Name'),
    error_code: t('Error code'),
    http_status: t('HTTP status code'),
    count: t('Count'),
    actor_id: t('User ID'),
    actor_name: t('Operator'),
    action: t('Action'),
    change: t('Change'),
    role: t('Role'),
    status: t('Status'),
    plan_id: t('Plan ID'),
    expires_at: t('Expiration Time'),
    setting_key: t('Setting Key'),
    event: t('Event type'),
    entity_id: t('ID'),
    occurred_at: t('Time'),
    observed_at: t('Time'),
    order_amount: t('Amount'),
  }
}
