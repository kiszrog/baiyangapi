import { createFileRoute } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { useEffect, useRef } from 'react'
import { useTheme } from '@/context/theme-provider'

import { PublicHeader } from '@/components/layout/components/public-header'

export const Route = createFileRoute('/intelligence-monitor')({
  component: IntelligenceMonitor,
})

function IntelligenceMonitor() {
  const { t } = useTranslation()
  const { resolvedTheme } = useTheme()
  const frame = useRef<HTMLIFrameElement>(null)
  const syncTheme = () => frame.current?.contentWindow?.postMessage({ type: 'demo-theme', theme: resolvedTheme }, window.location.origin)
  useEffect(() => {
    frame.current?.contentWindow?.postMessage({ type: 'demo-theme', theme: resolvedTheme }, window.location.origin)
  }, [resolvedTheme])

  return (
    <div className='bg-background h-svh overflow-hidden pt-20'>
      <PublicHeader />
      <iframe
        ref={frame}
        onLoad={syncTheme}
        title={t('IQ Test')}
        src='/intelligence-monitor/embed'
        className='block h-full w-full border-0'
      />
    </div>
  )
}
