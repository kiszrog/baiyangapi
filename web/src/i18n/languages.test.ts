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
import { describe, expect, test } from 'vitest'
import { INTERFACE_LANGUAGE_OPTIONS, convertDetectedLanguage, normalizeInterfaceLanguage } from './languages'

describe('Chinese and English only', () => {
  test('offers exactly Simplified Chinese and English', () => {
    expect(INTERFACE_LANGUAGE_OPTIONS.map(x => x.code)).toEqual(['zhCN', 'en'])
  })
  test.each(['zh', 'zh-CN', 'zh_CN', 'zh-Hans', 'zhCN', 'zh-TW', 'zhTW', 'zh-Hant-TW', 'zh-HK'])(
    'maps Chinese locale %s to Simplified Chinese', value => {
      expect(convertDetectedLanguage(value)).toBe('zhCN')
      expect(normalizeInterfaceLanguage(value)).toBe('zhCN')
    }
  )
  test.each(['fr', 'fr-FR', 'ja', 'ru', 'vi', 'en', 'en-US', '', undefined])(
    'maps unsupported locale %s to English', value => {
      expect(normalizeInterfaceLanguage(value)).toBe('en')
      expect(convertDetectedLanguage(value ?? '')).toBe('en')
    }
  )
})
