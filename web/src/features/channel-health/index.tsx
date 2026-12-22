// New API adaptation of the grouped channel-health card/timeline concept.
// Reference: kiss-kedaya/sub2api c33e30e158a3c7eed0ac11d6dac99762a53af00f.
import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { PublicHeader } from '@/components/layout/components/public-header'
import { EmptyState } from '@/components/empty-state'
import { Button } from '@/components/ui/button'
import { Popover, PopoverTrigger, PopoverContent, PopoverTitle } from '@/components/ui/popover'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { type GroupModelRule, type HealthCatalog } from './group-model-picker'
import { PlatformSettings, type HealthPlatform } from './platform-settings'
import './channel-health.css'

type HealthState = 'unknown' | 'healthy' | 'warning' | 'critical'
type Metric = { success_rate: number | null; ttft_ms: number | null; duration_ms: number | null; cache_rate: number | null; sample_count?: number; success_count?: number; failure_count?: number; status: HealthState }
type HealthRow = Metric & { group: string; model: string; last_seen: number; latest_request_at?: number; ttft_samples?: number; cache_samples?: number; examined_samples?: number; buckets: (Metric & { start: number })[] }
type HealthData = { enabled: boolean; updated_at?: number; captured_at?: number; next_update_at?: number; refreshing?: boolean; last_refresh_failed?: boolean; refresh_seconds: number; minimum_samples?: number; rows: HealthRow[]; platforms?: HealthPlatform[]; groups?: { name: string; label: string; ratio: number }[] }
type Config = { enabled: boolean; refresh_seconds: number; minimum_samples: number; healthy_rate: number; warning_rate: number; groups: string[]; models: string[]; group_models: Record<string,string[]>; group_order?: string[]; platforms?: HealthPlatform[] }

export function ChannelHealth() {
 const { t, i18n } = useTranslation()
 const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
 const root = useAuthStore(s => (s.auth.user?.role ?? 0) >= 100)
 const [openBucket, setOpenBucket] = useState<string | null>(null)
 const [platform, setPlatform] = useState<string | null>(null)
 const [models, setModels] = useState<Map<string, string>>(new Map())
 const [search, setSearch] = useState('')
 const [config, setConfig] = useState<Config | null>(null)
 const [saving, setSaving] = useState(false)
 const [seconds, setSeconds] = useState(60)
 const [groupRules,setGroupRules]=useState<GroupModelRule[]>([])
 const [catalog,setCatalog]=useState<HealthCatalog>({groups:[]})
 const [platforms,setPlatforms]=useState<HealthPlatform[]>([])
 const query = useQuery({
  queryKey: ['channel-health'],
  queryFn: async () => {
   const response = await api.get('/api/channel-health', { skipErrorHandler: true })
   return requireServerSuccess(response.data)?.data as HealthData
  },
  refetchInterval: q => {
   const value=q.state.data
   // Align browser fetches to server hour boundaries; brief polls only while
   // the hourly snapshot is being replaced, never triggering log scans.
   if(!value?.next_update_at) return 5000
   const until=value.next_update_at*1000-Date.now()
   return value.refreshing || until<=0 ? 3000 : until+1500
  },
  refetchOnWindowFocus:false,
  refetchOnReconnect:false,
  retry: false,
 })
 const data = query.data
 const byGroup = new Map<string, HealthRow[]>()
 for (const group of data?.groups ?? []) byGroup.set(group.name, [])
 for (const row of data?.rows ?? []) {
  if (!byGroup.has(row.group)) byGroup.set(row.group, [])
  byGroup.get(row.group)!.push(row)
 }
 const configured = data?.platforms ?? []
 const assigned = new Set(configured.flatMap(item => item.groups))
 const sections = [
  ...configured.map(item => ({ key: item.name, name: item.name, groups: item.groups.filter(name => byGroup.has(name)) })),
  { key: '', name: t('Other'), groups: [...byGroup.keys()].filter(name => !assigned.has(name)) },
 ].filter(item => item.groups.length > 0)
 const active = sections.find(item => item.key === platform) ?? sections[0]
 const term = search.trim().toLowerCase()
 const visibleGroups = (active?.groups ?? []).filter(name =>
  !term || byGroup.get(name)?.some(row => row.model.toLowerCase().includes(term)))
 const statusLabel: Record<HealthState, string> = { unknown: t('Insufficient data'), healthy: t('Channel operational'), warning: t('Channel unhealthy'), critical: t('Channel unavailable') }
 const number = (v: number | null | undefined, suffix: string) => v == null ? '—' : `${formatNumber(v, locale)}${suffix}`
 const time = (v: number | undefined) => v ? new Date(v * 1000).toLocaleString(locale) : '—'
 const openSettings = async () => {
  try {
   const [response,pricingResponse] = await Promise.all([api.get('/api/channel-health/config'),api.get('/api/pricing')])
   const pricing = requireServerSuccess(pricingResponse.data) as {usable_group:Record<string,string>;data:{model_name:string;enable_groups:string[]}[]}
   setCatalog({groups:Object.entries(pricing.usable_group ?? {}).map(([name,label])=>({name,label:label || name,models:[...new Set((pricing.data ?? []).filter(model=>model.enable_groups?.includes(name)||model.enable_groups?.includes('all')).map(model=>model.model_name))].sort()}))})
   const value = requireServerSuccess(response.data)?.data as Config
   setPlatforms((value.platforms??[]).map(platform=>({...platform,id:crypto.randomUUID()})))
   setConfig({ ...value,models:value.models ?? [],group_models:value.group_models ?? {} });setSeconds(value.refresh_seconds)
   const names=[...new Set([...(value.group_order ?? []),...Object.keys(value.group_models ?? {})])].filter(name=>Object.hasOwn(value.group_models ?? {},name))
   const entries: [string,string[]][]=names.map(name=>[name,value.group_models[name]])
   if(entries.length===0 && value.groups.length>0) value.groups.forEach(g=>entries.push([g,value.models ?? []]))
   setGroupRules(entries.map(([group,models])=>({id:crypto.randomUUID(),group,models,all:models.length===0,search:''})))
  } catch { toast.error(t('Failed to load settings')) }
 }
 const saveSettings = async () => {
  if (!config) return
  const mapping:Record<string,string[]>=Object.create(null)
  for(const rule of groupRules){
   const name=rule.group.trim()
   if(!name || Object.hasOwn(mapping,name)){toast.error(t('Group names must be nonempty and unique'));return}
   if(!rule.all && rule.models.length===0){toast.error(t('Select at least one model or enable all models in this group.'));return}
   mapping[name]=rule.all?[]:[...new Set(rule.models)]
  }
  const names=platforms.map(platform=>platform.name.trim())
  if(names.some(name=>!name||name==='其他'||name.toLowerCase()==='other')||new Set(names).size!==names.length){toast.error(t('Platform names must be nonempty, unique, and not Other.'));return}
  setSaving(true)
  try {
   const response = await api.put('/api/channel-health/config', { ...config, refresh_seconds: seconds,groups:[],models:[],group_models:mapping,group_order:groupRules.map(rule=>rule.group.trim()),platforms:platforms.map(platform=>({name:platform.name.trim(),groups:(platform.ruleIds?platform.ruleIds.flatMap(id=>groupRules.filter(rule=>rule.id===id).map(rule=>rule.group.trim())):platform.groups).filter(name=>Object.hasOwn(mapping,name))})) })
   requireServerSuccess(response.data)
   toast.success(t('Settings saved'));setConfig(null);await query.refetch()
  } catch { toast.error(t('Failed to save settings')) }
  finally { setSaving(false) }
 }
 return <div className='bg-background min-h-svh pt-20'>
  <PublicHeader />
  <main className='health-page mx-auto max-w-7xl px-4 py-8 sm:px-6'>
   <header className='mb-7 flex flex-wrap items-start justify-between gap-4'>
    <div><h1 className='text-2xl font-semibold tracking-tight'>{t('Channel health')}</h1>
     <p className='text-muted-foreground mt-2 max-w-2xl text-sm leading-6'>{t('Health is calculated from real requests in the last 24 hours. No traffic is not a successful check.')}</p>
    </div>
    <div className='flex flex-wrap gap-2'>
     {root && <Button variant='outline' onClick={() => void openSettings()}>{t('Monitor settings')}</Button>}
    </div>
   </header>
   {config && <section className='bg-card mb-6 rounded-2xl border p-5' aria-label={t('Monitor settings')}>
    <div className='mb-4 flex items-center justify-between'><h2 className='font-semibold'>{t('Monitor settings')}</h2><Button variant='ghost' onClick={() => setConfig(null)}>{t('Close')}</Button></div>
    <div className='grid min-w-0 grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3'>
     <label className='flex items-center gap-3 text-sm'><Switch checked={config.enabled} onCheckedChange={enabled => setConfig({ ...config, enabled })} />{t('Public status enabled')}</label>
     <label className='space-y-2 text-sm'>{t('Refresh interval in seconds')}<Input type='number' min={30} max={300} value={seconds} onChange={e => setSeconds(Number(e.target.value))} /></label>
     <label className='space-y-2 text-sm'>{t('Minimum samples')}<Input type='number' min={1} max={1000} value={config.minimum_samples} onChange={e => setConfig({ ...config, minimum_samples: Number(e.target.value) })} /></label>
     <label className='space-y-2 text-sm'>{t('Healthy success rate')}<Input type='number' min={1} max={100} value={config.healthy_rate} onChange={e => setConfig({ ...config, healthy_rate: Number(e.target.value) })} /></label>
     <label className='space-y-2 text-sm'>{t('Warning success rate')}<Input type='number' min={0} max={99} value={config.warning_rate} onChange={e => setConfig({ ...config, warning_rate: Number(e.target.value) })} /></label>
     <PlatformSettings catalog={catalog} rules={groupRules} onRulesChange={setGroupRules} platforms={platforms} onPlatformsChange={setPlatforms} />
    </div>
    <Button className='mt-5' onClick={() => void saveSettings()} disabled={saving}>{saving ? t('Saving...') : t('Save')}</Button>
   </section>}
   {active && <div className='mb-5 flex flex-wrap items-center justify-between gap-3'>
    <div className='flex flex-wrap gap-2' role='group' aria-label={t('Platform')}>
     {sections.map(item => <Button key={item.key} variant={item === active ? 'default' : 'outline'}
      aria-pressed={item === active} onClick={() => {setPlatform(item.key); setSearch(''); setOpenBucket(null)}}>
      {item.name} <span className='opacity-70'>{item.groups.length}</span>
     </Button>)}
    </div>
    <Input className='w-full sm:w-48' aria-label={t('Search models')} placeholder={t('Search models')} value={search} onChange={e => setSearch(e.target.value)} />
   </div>}
   {query.isError && <div role='alert' className='mb-6 rounded-xl border border-red-500/30 bg-red-500/5 p-5 text-sm'><strong>{t('Health data is unavailable')}</strong><p className='mt-2'>{t('Statistics could not be refreshed. Previous results must not be treated as current health.')}</p></div>}
   {query.isPending && !data && <p role='status' className='text-muted-foreground py-16 text-center'>{t('Loading...')}</p>}
   {!query.isPending && !query.isError && data?.enabled === false && <EmptyState title={t('Status page disabled')} />}
   {!query.isPending && !query.isError && data?.enabled !== false && !active && <EmptyState title={t('No channel health data')} description={t('Configure enabled channels and public groups first. Real request history will appear here automatically.')} />}
   {active && visibleGroups.length === 0 && <EmptyState title={t('No results found')} />}
   {active && <section className='grid gap-4 md:grid-cols-2 xl:grid-cols-3' aria-label={active.name}>
    {visibleGroups.map(name => {
     const options = (byGroup.get(name) ?? []).filter(item => item.model.toLowerCase().includes(term))
     const row = options.find(item => item.model === models.get(name)) ?? options[0]
     const meta = data?.groups?.find(g => g.name === name)
     if (!row) return <article key={name} className='bg-card rounded-xl border p-4'><h2 className='font-semibold'>{name}</h2><p>{t('Insufficient data')}</p></article>
     return <article key={name} className='health-card bg-card min-w-0 rounded-xl border p-4'>
      <header className='flex items-start justify-between gap-3'>
       <div className='min-w-0'><h2 className='break-words font-semibold'>{name}</h2>
        <div className='text-muted-foreground mt-1 flex flex-wrap items-center gap-2 text-xs'>
         {options.length > 1 ? <select aria-label={t('Model')} className='bg-background max-w-full rounded border p-1'
          value={row.model} onChange={e => setModels(new Map(models).set(name, e.target.value))}>
          {options.map(item => <option key={item.model}>{item.model}</option>)}
         </select> : <span className='break-all'>{row.model}</span>}
         {meta && <span title={t('Multiplier')}>×{number(meta.ratio, '')}</span>}
        </div>
       </div>
       <span className={`health-badge health-${row.status}`}>{statusLabel[row.status]}</span>
      </header>
      <dl className='my-4 grid grid-cols-3 gap-2'>
       <div className='min-w-0'><dt className='text-muted-foreground text-xs'>{t('Success rate')}</dt><dd className='mt-2 font-mono text-lg font-semibold'>{number(row.success_rate, '%')}</dd></div>
       <div className='min-w-0'><dt className='text-muted-foreground text-xs'>{t('First token latency')}</dt><dd className='mt-2 font-mono text-lg font-semibold'>{number(row.ttft_ms == null ? null : row.ttft_ms / 1000, 's')}</dd></div>
       <div className='min-w-0'><dt className='text-muted-foreground text-xs'>{t('Cache read rate')}</dt><dd className='mt-2 font-mono text-lg font-semibold'>{number(row.cache_rate, '%')}</dd></div>
      </dl>
      <div className='health-timeline' aria-label={t('24-hour health history')}>
       {(row.buckets ?? []).map(bucket => {
        const key = JSON.stringify([row.group, row.model, bucket.start])
        const label = `${time(bucket.start)} · ${statusLabel[bucket.status]} · ${number(bucket.success_rate, '%')}`
        return <Popover key={key} open={openBucket === key} onOpenChange={(open, details) => { if (details.reason === 'escape-key') return; setOpenBucket(open ? key : null) }}>
         <PopoverTrigger aria-label={label} onKeyDown={event => { if (event.key === 'Enter' || event.key === ' ') event.preventDefault() }} className={`health-segment health-${bucket.status}`} />
         <PopoverContent className='health-history-popup max-w-[calc(100vw-2rem)] p-4' side='top' collisionPadding={16}>
          <PopoverTitle>{row.group} · {row.model}</PopoverTitle>
          <p className='text-muted-foreground text-xs'>{time(bucket.start)} — {time(bucket.start + 3600)}</p>
          <dl className='grid grid-cols-2 gap-x-4 gap-y-2 text-sm'>
           <dt>{t('Status')}</dt><dd>{statusLabel[bucket.status]}</dd>
           <dt>{t('Success rate')}</dt><dd>{number(bucket.success_rate, '%')}</dd>
           <dt>{t('First token P50')}</dt><dd>{number(bucket.ttft_ms == null ? null : bucket.ttft_ms / 1000, 's')}</dd>
           <dt>{t('Cache read rate')}</dt><dd>{number(bucket.cache_rate, '%')}</dd>
          </dl>
          <p className='text-muted-foreground text-xs'>{t('All requests in this hour; retries are deduplicated.')}</p>
         </PopoverContent>
        </Popover>
       })}
      </div>
      <div className='text-muted-foreground mt-2 flex justify-between text-xs'><span>{t('24 hours ago')}</span><span>{t('Now')}</span></div>
     </article>
    })}
   </section>}
  </main>
 </div>
}
