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
import { render, screen } from '@testing-library/react'
import { lazy, act } from 'react'
import { expect, it } from 'vitest'
import type { TFunction } from 'i18next'
import { createSectionRegistry } from './section-registry'

it('keeps navigation metadata available while lazy settings content loads', async () => {
  let finish!: (value: { default: () => React.ReactNode }) => void
  const Section = lazy(() => new Promise<{default: () => React.ReactNode}>(resolve => { finish = resolve }))
  const registry = createSectionRegistry({
    sections: [{ id: 'test', titleKey: 'Test Settings', build: (_settings: {}) => <Section /> }],
    defaultSection: 'test', basePath: '/system/test',
  })
  expect(registry.getSectionNavItems(((key: string) => key) as TFunction)).toEqual([
    {title:'Test Settings', url:'/system/test?section=test'},
  ])
  render(registry.getSectionContent('test', {}))
  expect(screen.queryByText('Loaded settings')).not.toBeInTheDocument()
  await act(async () => finish({default: () => <div>Loaded settings</div>}))
  expect(await screen.findByText('Loaded settings')).toBeInTheDocument()
})
