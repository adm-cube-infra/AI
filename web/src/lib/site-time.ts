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
import { TZDate } from 'react-day-picker'

export const siteTimeZone = 'Asia/Shanghai'

export function siteDate(value: Date | number = Date.now()) {
  return new TZDate(Number(value), siteTimeZone)
}

export function siteDay(year: number, month: number, day = 1) {
  return new TZDate(year, month, day, siteTimeZone)
}

// datetime-local controls emit wall time, without a zone.
export function parseSiteInput(value: string) {
  return new Date(
    /^\d{4}-\d\d-\d\dT\d\d:\d\d(?::\d\d(?:\.\d+)?)?$/.test(value)
      ? value + '+08:00'
      : value
  )
}
