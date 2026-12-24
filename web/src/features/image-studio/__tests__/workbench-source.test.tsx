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
import { fireEvent, render, screen } from '@testing-library/react'
import { createInstance } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { describe, expect, test, vi } from 'vitest'

import {
  ImagePromptForm,
  type ImagePromptFormProps,
} from '../components/image-prompt-form'
import { DEFAULT_CONFIG } from '../lib/storage'

const i18n = createInstance()
await i18n.use(initReactI18next).init({
  lng: 'en',
  resources: { en: { translation: {} } },
})

const KEY = {
  id: 1,
  name: 'Default key',
  group: 'default',
  remainQuota: 5000,
  unlimitedQuota: false,
}

function formProps(
  overrides: Partial<ImagePromptFormProps> = {}
): ImagePromptFormProps {
  return {
    keys: [KEY],
    selectedKey: KEY,
    onSelectKey: vi.fn(),
    models: [{ value: 'gpt-image-1', label: 'gpt-image-1' }],
    quantity: 1,
    onQuantityChange: vi.fn(),
    config: { ...DEFAULT_CONFIG, model: 'gpt-image-1' },
    onConfigChange: vi.fn(),
    prompt: 'a cat',
    onPromptChange: vi.fn(),
    isGenerating: false,
    canGenerate: true,
    onGenerate: vi.fn(),
    onCancel: vi.fn(),
    ...overrides,
  }
}

function renderForm(overrides: Partial<ImagePromptFormProps> = {}) {
  const props = formProps(overrides)

  render(
    <I18nextProvider i18n={i18n}>
      <ImagePromptForm {...props} />
    </I18nextProvider>
  )

  return props
}

test('offers site keys and quantity without external credentials or usage controls', () => {
  const props = renderForm()
  expect(screen.getByLabelText('API Key')).toBeInTheDocument()
  expect(screen.queryByText('Key source')).toBeNull()
  expect(screen.queryByText('Show all models')).toBeNull()
  expect(screen.getByLabelText('Decrease quantity')).toBeDisabled()
  fireEvent.click(screen.getByLabelText('Increase quantity'))
  expect(props.onQuantityChange).toHaveBeenCalledWith(2)
})

describe('workbench parameters', () => {
  test('never asks for a size, for any model', () => {
    // The pixels follow from the ratio and the resolution, so the panel must
    // not offer a number the user would then try to reconcile — not even for a
    // model that only draws a few fixed shapes.
    for (const model of [
      'gpt-image-2',
      'gpt-image-1',
      'dall-e-3',
      'image-01',
    ]) {
      const { unmount } = render(
        <I18nextProvider i18n={i18n}>
          <ImagePromptForm
            {...formProps({ config: { ...DEFAULT_CONFIG, model } })}
          />
        </I18nextProvider>
      )

      expect(screen.queryByLabelText('Size')).not.toBeInTheDocument()
      expect(screen.getByLabelText('Aspect ratio')).toBeInTheDocument()
      unmount()
    }
  })

  test('shows the resolution only when the model has more than one to offer', () => {
    // GPT Image 2 offers tiers per ratio, so the control is real…
    renderForm({ config: { ...DEFAULT_CONFIG, model: 'gpt-image-2' } })
    expect(screen.getByLabelText('Resolution')).toBeInTheDocument()
  })

  test('drops the resolution for a model with one size per shape', () => {
    // …while GPT Image 1 draws one size per shape: nothing to choose.
    renderForm({ config: { ...DEFAULT_CONFIG, model: 'gpt-image-1' } })
    expect(screen.queryByLabelText('Resolution')).not.toBeInTheDocument()
  })

  test('leaves out a control that has a single answer', () => {
    // DALL·E 2 draws squares only, so the ratio cannot vary; its three official
    // sizes are what the resolution offers.
    renderForm({ config: { ...DEFAULT_CONFIG, model: 'dall-e-2' } })

    expect(screen.queryByLabelText('Size')).not.toBeInTheDocument()
    expect(screen.queryByLabelText('Aspect ratio')).not.toBeInTheDocument()
    expect(screen.getByLabelText('Resolution')).toBeInTheDocument()
  })

  test('offers the Base64 switch only to Grok and Agnes and reports it', () => {
    for (const model of ['grok-2-image-1212', 'agnes-image-2.5-flash']) {
      const { unmount } = render(
        <I18nextProvider i18n={i18n}>
          <ImagePromptForm
            {...formProps({ config: { ...DEFAULT_CONFIG, model } })}
          />
        </I18nextProvider>
      )

      expect(
        screen.getByRole('switch', { name: 'Return Base64' })
      ).toHaveAttribute('aria-checked', 'false')
      unmount()
    }

    renderForm({ config: { ...DEFAULT_CONFIG, model: 'gpt-image-1' } })
    expect(
      screen.queryByRole('switch', { name: 'Return Base64' })
    ).not.toBeInTheDocument()
  })

  test('reports the Base64 switch turning on', () => {
    const props = renderForm({
      config: { ...DEFAULT_CONFIG, model: 'agnes-image-2.5-flash' },
    })

    fireEvent.click(screen.getByRole('switch', { name: 'Return Base64' }))
    expect(props.onConfigChange).toHaveBeenCalledWith({ returnBase64: true })
  })
})
