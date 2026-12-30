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
import { expect, test } from 'vitest'

import displayTime from './dayjs'
import { parseSiteInput, siteDay } from './site-time'
import { getStartOfDay, getEndOfDay } from './time'

test('Beijing midnight maps to the same instant across browser zones', () => {
  for (const month of ['01', '07']) {
    const before = new Date(`2026-${month}-15T15:59:59.000Z`)
    const after = new Date(before.getTime() + 1000)
    expect(displayTime(before).format('DD HH:mm:ss')).toBe('15 23:59:59')
    expect(displayTime.unix(+after / 1000).format('DD HH:mm:ss')).toBe(
      '16 00:00:00'
    )
    expect(displayTime(after).valueOf()).toBe(+after)
    expect(+getStartOfDay(after)).toBe(+after)
    expect(+getEndOfDay(before)).toBe(+after - 1)
    expect(+parseSiteInput(`2026-${month}-16T00:00`)).toBe(+after)
    expect(+siteDay(2026, Number(month) - 1, 16)).toBe(+after)
  }
})
