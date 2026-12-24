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
import { Sparkles, Square } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardFooter,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Combobox } from '@/components/ui/combobox'
import type { ComboboxInputOption } from '@/components/ui/combobox-input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { cn } from '@/lib/utils'

import { PROMPT_MAX_LENGTH } from '../constants'
import type { ImageKeyOption } from '../hooks/use-image-key'
import type {
  ImageStudioConfig,
} from '../types'
import { ImageKeySelect } from './image-key-select'
import { ImageParameterFields } from './image-parameter-fields'

export interface ImagePromptFormProps {
  keys: ImageKeyOption[]
  selectedKey: ImageKeyOption | null
  onSelectKey: (id: number) => void
  models: ComboboxInputOption[]
  quantity: number
  onQuantityChange: (value: number) => void
  config: ImageStudioConfig
  onConfigChange: (patch: Partial<ImageStudioConfig>) => void
  prompt: string
  onPromptChange: (value: string) => void
  isGenerating: boolean
  canGenerate: boolean
  onGenerate: () => void
  onCancel: () => void
}

/** Prompt, key, model and parameters — everything one generation needs. */
export function ImagePromptForm(props: ImagePromptFormProps) {
  const { t } = useTranslation()
  const isPromptAtLimit = props.prompt.length >= PROMPT_MAX_LENGTH
  return (
    <Card className='gap-4'>
      <CardHeader>
        <CardTitle className='text-base'>{t('Generate an image')}</CardTitle>
      </CardHeader>
      <CardContent className='space-y-4'>
          <div className='space-y-2'>
            <Label htmlFor='image-studio-key'>{t('API Key')}</Label>
            <ImageKeySelect
              keys={props.keys}
              selectedKey={props.selectedKey}
              onSelect={props.onSelectKey}
              disabled={props.isGenerating}
            />
          </div>

        <div className='space-y-2'>
          <div className='flex items-center justify-between gap-4'>
            <Label htmlFor='image-studio-model'>{t('Model')}</Label>
          </div>
          <div className='flex items-center gap-2'>
            <Combobox
              id='image-studio-model'
              className='flex-1'
              options={props.models}
              value={props.config.model}
              onValueChange={(value) =>
                props.onConfigChange({ model: value ?? '' })
              }
              placeholder={t('Select a model')}
              searchPlaceholder={t('Search models...')}
              emptyText={t('No models available')}
              disabled={props.isGenerating}
            />
          </div>
          <p className='text-muted-foreground text-xs'>
            {t(
              'These settings are generic; what the selected model actually accepts takes precedence.'
            )}
          </p>
        </div>

        <ImageParameterFields
          config={props.config}
          onConfigChange={props.onConfigChange}
          disabled={props.isGenerating}
        />

        <div className='space-y-2'>
          <div className='text-sm font-medium'>{t('Image quantity')}</div>
          <div className='flex items-center justify-between rounded-full border px-2'>
            <Button type='button' variant='ghost' aria-label={t('Decrease quantity')} disabled={props.isGenerating || props.quantity <= 1} onClick={() => props.onQuantityChange(props.quantity - 1)}>−</Button>
            <output aria-live='polite' className='tabular-nums'>{props.quantity}</output>
            <Button type='button' variant='ghost' aria-label={t('Increase quantity')} disabled={props.isGenerating || props.quantity >= 10} onClick={() => props.onQuantityChange(props.quantity + 1)}>+</Button>
          </div>
        </div>

        <div className='space-y-2'>
          <div className='flex items-center justify-between gap-4'>
            <Label htmlFor='image-studio-prompt'>{t('Prompt')}</Label>
            <span
              className={cn(
                'text-muted-foreground text-xs tabular-nums',
                isPromptAtLimit && 'text-destructive'
              )}
            >
              {t('Characters: {{used}} / {{max}}', {
                used: props.prompt.length,
                max: PROMPT_MAX_LENGTH,
              })}
            </span>
          </div>
          <Textarea
            id='image-studio-prompt'
            value={props.prompt}
            onChange={(event) => props.onPromptChange(event.target.value)}
            onKeyDown={(event) => {
              if ((event.metaKey || event.ctrlKey) && event.key === 'Enter') {
                event.preventDefault()
                if (props.canGenerate) {
                  props.onGenerate()
                }
              }
            }}
            placeholder={t('Describe the image you want to generate')}
            rows={5}
            maxLength={PROMPT_MAX_LENGTH}
            className='min-h-24 resize-y'
            disabled={props.isGenerating}
          />
        </div>
      </CardContent>
      <CardFooter className='gap-2'>
        {props.isGenerating ? (
          <Button type='button' variant='outline' onClick={props.onCancel}>
            <Square aria-hidden='true' className='size-4' />
            {t('Cancel')}
          </Button>
        ) : null}
        <Button
          type='button'
          onClick={props.onGenerate}
          disabled={!props.canGenerate}
        >
          <Sparkles aria-hidden='true' className='size-4' />
          {props.isGenerating ? t('Generating...') : t('Generate')}
        </Button>
      </CardFooter>
    </Card>
  )
}
