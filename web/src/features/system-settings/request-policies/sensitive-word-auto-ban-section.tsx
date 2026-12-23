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
import { zodResolver } from '@hookform/resolvers/zod'
import { useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import * as z from 'zod'

import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { Switch } from '@/components/ui/switch'

import {
  SettingsForm,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'

const autoBanSchema = z.object({
  CheckSensitiveOnPromptEnabled: z.boolean(),
  SensitiveWords: z.string(),
  SensitiveWordAutoBanEnabled: z.boolean(),
  SensitiveWordAutoBanThreshold: z.number().int().min(1).max(10000),
})

type AutoBanValues = z.infer<typeof autoBanSchema>

type SensitiveWordAutoBanSectionProps = {
  defaultValues: AutoBanValues
}

export function SensitiveWordAutoBanSection(
  props: SensitiveWordAutoBanSectionProps
) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const form = useForm<AutoBanValues>({
    resolver: zodResolver(autoBanSchema),
    values: props.defaultValues,
  })
  const enabled = useWatch({
    control: form.control,
    name: 'SensitiveWordAutoBanEnabled',
  })
  const { isDirty, isSubmitting } = form.formState

  const onSubmit = async (values: AutoBanValues) => {
    // Apply the new threshold before enabling. Apply a requested disable first.
    const keys: (keyof AutoBanValues)[] = values.SensitiveWordAutoBanEnabled
      ? ['SensitiveWordAutoBanThreshold', 'SensitiveWordAutoBanEnabled']
      : ['SensitiveWordAutoBanEnabled', 'SensitiveWordAutoBanThreshold']

    try {
      for (const key of ['SensitiveWords', 'CheckSensitiveOnPromptEnabled', ...keys] as const) {
        if (values[key] !== props.defaultValues[key]) {
          await updateOption.mutateAsync({ key, value: String(values[key]) })
        }
      }
    } catch {
      // The option mutation displays the server error.
    }
  }
  const submit = form.handleSubmit(onSubmit)

  return (
    <SettingsSection title={t('Sensitive Word Triggers')}>
      <Form {...form}>
        <SettingsForm onSubmit={submit}>
          <SettingsPageFormActions
            onSave={submit}
            isSaving={isSubmitting}
            isSaveDisabled={!isDirty}
          />
          <FormField control={form.control} name='SensitiveWords' render={({ field }) => (
            <FormItem><FormLabel>{t('Sensitive words (one per line)')}</FormLabel>
              <FormControl><Textarea {...field} rows={6} /></FormControl><FormMessage />
            </FormItem>
          )} />
          <FormField control={form.control} name='CheckSensitiveOnPromptEnabled' render={({ field }) => (
            <SettingsSwitchItem><SettingsSwitchContent><FormLabel>{t('Check prompts for sensitive words')}</FormLabel></SettingsSwitchContent>
              <FormControl><Switch checked={field.value} onCheckedChange={field.onChange} /></FormControl>
            </SettingsSwitchItem>
          )} />
          <FormField
            control={form.control}
            name='SensitiveWordAutoBanEnabled'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>{t('Auto-ban repeat offenders')}</FormLabel>
                  <FormDescription>
                    {t(
                      'Bans the user once their cumulative sensitive-word trigger count reaches the threshold. The ban reason is recorded as prohibited_words.'
                    )}
                  </FormDescription>
                </SettingsSwitchContent>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                    disabled={isSubmitting}
                  />
                </FormControl>
              </SettingsSwitchItem>
            )}
          />
          <FormField
            control={form.control}
            name='SensitiveWordAutoBanThreshold'
            render={({ field }) => (
              <FormItem className='max-w-xs'>
                <FormLabel>{t('Auto-ban threshold')}</FormLabel>
                <div className='flex items-center gap-2'>
                  <FormControl>
                    <Input
                      {...field}
                      type='number'
                      min={1}
                      max={10000}
                      step={1}
                      value={Number.isNaN(field.value) ? '' : field.value}
                      disabled={!enabled || isSubmitting}
                      onChange={(event) =>
                        field.onChange(event.currentTarget.valueAsNumber)
                      }
                    />
                  </FormControl>
                  <span className='text-muted-foreground text-sm'>
                    {t('times')}
                  </span>
                </div>
                <FormDescription>
                  {t(
                    'The user is banned as soon as the cumulative count reaches this value. Resetting the count on the violations page clears it.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
