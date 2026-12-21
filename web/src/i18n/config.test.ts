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
import { expect, it, vi } from 'vitest'

it.each(['fr', 'ja', 'ru', 'vi', 'zhTW', 'zh-CN', 'en-US'])(
  'recovers a saved legacy language %s with only two resource bundles', async legacy => {
    localStorage.setItem('i18nextLng', legacy)
    vi.resetModules()
    vi.doMock('i18next', async () => {
      const actual = await vi.importActual<typeof import('i18next')>('i18next')
      return { ...actual, default: actual.createInstance() }
    })
    const { default: i18n, resources } = await import('./config')
    expect(Object.keys(resources).sort()).toEqual(['en', 'zhCN'])
    expect(i18n.options.supportedLngs).toEqual(['en', 'zhCN', 'cimode'])
    expect(i18n.language).toBe(legacy.startsWith('zh') ? 'zhCN' : 'en')
    await i18n.changeLanguage('zhCN')
    expect(i18n.t('Sign in')).toBe('登录')
    await i18n.changeLanguage('en')
    expect(i18n.t('Sign in')).toBe('Sign in')
    for (const code of ['fr', 'ja', 'ru', 'vi', 'zhTW']) {
      expect(i18n.hasResourceBundle(code, 'translation')).toBe(false)
    }
  }
)
