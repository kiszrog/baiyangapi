import { useState, type ReactNode } from 'react'
import { Reorder, useDragControls } from 'motion/react'
import { ChevronRight, GripVertical } from 'lucide-react'
import { Collapsible, CollapsibleTrigger, CollapsibleContent } from '@/components/ui/collapsible'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'

export type HealthCatalog = { groups: { name: string; label: string; models: string[] }[] }
export type GroupModelRule = { id: string; group: string; models: string[]; all: boolean; search: string }

type Props = { catalog: HealthCatalog; rules: GroupModelRule[]; onChange: (rules: GroupModelRule[]) => void }

function SortableGroupRule(props: { rule: GroupModelRule; onMove: (direction: number) => void; children: ReactNode }) {
 const { t } = useTranslation()
 const controls = useDragControls()
 return <Reorder.Item value={props.rule.id} dragListener={false} dragMomentum={false} dragControls={controls} className='relative list-none'>
  <Button type='button' variant='ghost' size='icon-sm' className='text-muted-foreground absolute left-2 top-5 z-10 cursor-grab touch-none active:cursor-grabbing' aria-label={t('Drag {{group}} to reorder', { group: props.rule.group || t('New group') })}
   onPointerDown={event => controls.start(event)}
   onKeyDown={event => { if (event.key === 'ArrowUp' || event.key === 'ArrowDown') { event.preventDefault();props.onMove(event.key === 'ArrowUp' ? -1 : 1) } }}>
   <GripVertical aria-hidden='true' className='size-4' />
  </Button>
  {props.children}
 </Reorder.Item>
}

export function GroupModelPicker(props: Props) {
 const { t } = useTranslation()
 const [expanded,setExpanded]=useState<Record<string,boolean>>(() => Object.fromEntries(props.rules.map((rule,index) => [rule.id,index===0 || !rule.group])))
 const move = (id: string, direction: number) => {
  const index = props.rules.findIndex(rule => rule.id === id)
  const target = index + direction
  if (index < 0 || target < 0 || target >= props.rules.length) return
  const rules = [...props.rules]
  const [rule] = rules.splice(index,1)
  rules.splice(target,0,rule)
  props.onChange(rules)
 }
 const update = (id: string, patch: Partial<GroupModelRule>) => props.onChange(props.rules.map(rule => rule.id === id ? { ...rule, ...patch } : rule))
 return <section className='min-w-0 space-y-3 sm:col-span-2 lg:col-span-3' aria-label={t('Group model visibility')}>
  <div className='flex flex-wrap items-center justify-between gap-2'><h3 className='text-sm font-medium'>{t('Group model visibility')}</h3><Button variant='outline' onClick={() => { const id=crypto.randomUUID();setExpanded(state=>({...state,[id]:true}));props.onChange([...props.rules, { id, group: '', models: [], all: true, search: '' }]) }}>{t('Add group rule')}</Button></div>
  <p className='text-muted-foreground text-xs leading-5'>{t('Select an existing group, then choose its models. No rules shows all public groups and models.')}</p>
   <Reorder.Group axis='y' values={props.rules.map(rule => rule.id)} onReorder={ids => props.onChange(ids.flatMap(id => props.rules.filter(rule => rule.id === id)))} className='space-y-3'>
   {props.rules.map(rule => {
   const current = props.catalog.groups.find(group => group.name === rule.group)
   const groups = [...props.catalog.groups]
   if (rule.group && !current) groups.push({ name: rule.group, label: rule.group, models: [] })
   const available = current?.models ?? []
   const options = [...new Set([...available, ...rule.models])].filter(name => name.toLowerCase().includes(rule.search.toLowerCase()))
   const open=expanded[rule.id] ?? !rule.group
   const summary=rule.all?t('Automatically includes current and newly added models'):rule.models.join(' · ') || t('No models selected')
   return <SortableGroupRule key={rule.id} rule={rule} onMove={direction => move(rule.id,direction)}><Collapsible open={open} onOpenChange={value=>setExpanded(state=>({...state,[rule.id]:value}))} className='overflow-hidden rounded-xl border bg-card data-open:border-primary/60'>
    <CollapsibleTrigger aria-label={`${t('Toggle group rule')}: ${rule.group || t('New group')}`} className='flex min-h-[78px] w-full items-center gap-3 py-4 pl-12 pr-4 text-left transition-colors hover:bg-muted/30'>
     <ChevronRight aria-hidden='true' className={`size-[18px] shrink-0 text-muted-foreground transition-transform ${open?'rotate-90':''}`} />
     <span className='min-w-0 flex-1'><span className='flex flex-wrap items-center gap-2'><strong className='text-sm font-semibold'>{rule.group || t('New group')}</strong><span className='rounded-md border px-2 py-0.5 text-xs text-primary'>{rule.all?t('All models'):t('{{count}} models selected',{count:rule.models.length})}</span></span><span className='mt-1 block truncate text-xs text-muted-foreground' title={summary}>{summary}</span></span>
     <span className='shrink-0 text-xs text-muted-foreground'>{open?t('Collapse rule'):t('Expand rule')}</span>
    </CollapsibleTrigger>
    <CollapsibleContent keepMounted className='space-y-4 border-t px-4 pb-4 pt-4'>
    <div className='flex flex-wrap items-end justify-between gap-3'>
     <div className='min-w-0 flex-1 space-y-2'><p className='text-sm'>{t('Group name')}</p>
      <Select value={rule.group || null} onValueChange={name => { if (name !== rule.group) update(rule.id, { group: name ?? '', models: [], all: true, search: '' }) }}>
       <SelectTrigger aria-label={t('Group name')} className='w-full min-w-0 max-w-full sm:min-w-48'><SelectValue>{rule.group || t('Select a group')}</SelectValue></SelectTrigger>
       <SelectContent>{groups.map(group => <SelectItem key={group.name} value={group.name} disabled={props.rules.some(other => other.id !== rule.id && other.group === group.name)}>{group.name}</SelectItem>)}</SelectContent>
      </Select>
     </div>
     <Button variant='outline' aria-label={t('Remove group rule')} onClick={() => props.onChange(props.rules.filter(other => other.id !== rule.id))}>{t('Remove')}</Button>
    </div>
    {rule.group && <div className='space-y-3'>
     <label className='flex cursor-pointer items-center gap-2 text-sm'><Checkbox checked={rule.all} onCheckedChange={checked => update(rule.id, { all: checked === true, models: checked ? [] : [...available] })} />{t('All models in this group')}</label>
     {!rule.all && <>
      <Input aria-label={t('Search models in this group')} placeholder={t('Search models in this group')} value={rule.search} onChange={event => update(rule.id, { search: event.target.value })} />
      <div className='grid max-h-64 gap-2 overflow-y-auto rounded-lg border p-3 sm:grid-cols-2'>
       {options.map(name => <label key={name} className='flex min-w-0 cursor-pointer items-start gap-2 text-sm'><Checkbox className='mt-0.5' checked={rule.models.includes(name)} onCheckedChange={checked => update(rule.id, { models: checked ? [...new Set([...rule.models, name])] : rule.models.filter(model => model !== name) })} /><span className='min-w-0 break-all'>{name}{!available.includes(name) && <span className='text-muted-foreground ml-2 text-xs'>{t('Not currently available')}</span>}</span></label>)}
       {options.length === 0 && <p className='text-muted-foreground text-sm'>{t('No matching models')}</p>}
      </div>
      {rule.models.length > 0 && <div className='space-y-2' aria-label={t('Selected model order')}><p className='text-muted-foreground text-xs'>{t('Selected model order')}</p>{rule.models.map((name,index)=><div key={name} className='flex min-w-0 items-center justify-between gap-2 rounded-lg border px-3 py-2'><span className='min-w-0 break-all text-xs'>{name}</span><span className='flex shrink-0 gap-1'>{[-1,1].map(delta=><Button key={delta} type='button' size='icon-sm' variant='ghost' disabled={index+delta<0||index+delta>=rule.models.length} aria-label={t(delta<0?'Move model up {{model}}':'Move model down {{model}}',{model:name})} onClick={()=>{const next=[...rule.models];[next[index],next[index+delta]]=[next[index+delta],next[index]];update(rule.id,{models:next})}}>{delta<0?'↑':'↓'}</Button>)}</span></div>)}</div>}
      {rule.models.length === 0 && <p role='alert' className='text-destructive text-xs'>{t('Select at least one model or enable all models in this group.')}</p>}
     </>}
    </div>}
    </CollapsibleContent>
   </Collapsible></SortableGroupRule>
  })}
  </Reorder.Group>
 </section>
}
