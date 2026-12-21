import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { GroupModelPicker, type GroupModelRule, type HealthCatalog } from './group-model-picker'

export type HealthPlatform = { id?: string; name: string; groups: string[]; ruleIds?: string[] }
type Props = { platforms: HealthPlatform[]; onPlatformsChange: (items: HealthPlatform[]) => void; rules: GroupModelRule[]; onRulesChange: (items: GroupModelRule[]) => void; catalog: HealthCatalog }

export function PlatformSettings({ platforms, onPlatformsChange, rules, onRulesChange, catalog }: Props) {
 const { t } = useTranslation()
 const update = (index: number, patch: Partial<HealthPlatform>) => onPlatformsChange(platforms.map((p,i) => i===index?{...p,...patch}:p))
 const move = (index: number, delta: number) => { const next=[...platforms];[next[index],next[index+delta]]=[next[index+delta],next[index]];onPlatformsChange(next) }
 const idsFor=(platform:HealthPlatform)=>platform.ruleIds??rules.filter(rule=>platform.groups.includes(rule.group)).map(rule=>rule.id)
 const assigned=new Set(platforms.flatMap(idsFor))
 function picker(index: number | null) {
  const selected=rules.filter(rule=>index===null?!assigned.has(rule.id):idsFor(platforms[index]).includes(rule.id))
  const ownIds=new Set(selected.map(rule=>rule.id))
  const outside=new Set(rules.filter(rule=>!ownIds.has(rule.id)).map(rule=>rule.group))
  const filteredCatalog={groups:catalog.groups.filter(group=>!outside.has(group.name))}
  return <><div className='space-y-2'>{selected.filter(rule=>rule.group).map(rule=><div key={rule.id} className='flex flex-wrap items-center justify-between gap-2 rounded-lg bg-muted/30 px-3 py-2'><span className='min-w-0 break-all text-xs'>{rule.group}</span><Select value={index===null?'other':String(index)} onValueChange={value=>{if(value==null)return;const next=platforms.map(p=>({...p,groups:p.groups.filter(name=>name!==rule.group),ruleIds:idsFor(p).filter(id=>id!==rule.id)}));if(value!=='other'){next[Number(value)].groups.push(rule.group);next[Number(value)].ruleIds.push(rule.id)};onPlatformsChange(next)}}><SelectTrigger className='min-w-36' aria-label={t('Platform for {{group}}',{group:rule.group})}><SelectValue>{index===null?t('Other'):platforms[index].name||t('Platform name')}</SelectValue></SelectTrigger><SelectContent><SelectItem value='other'>{t('Other')}</SelectItem>{platforms.map((p,i)=><SelectItem key={p.id??i} value={String(i)}>{p.name||t('Platform name')}</SelectItem>)}</SelectContent></Select></div>)}</div><GroupModelPicker catalog={filteredCatalog} rules={selected} onChange={next=>{
   // Rule IDs survive group/model edits and moving between platform partitions.
   const remaining=rules.filter(rule=>!ownIds.has(rule.id))
   onRulesChange([...remaining,...next])
   const otherPlatforms=platforms.map(p=>({...p,ruleIds:idsFor(p)}))
   if(index!==null)otherPlatforms[index]={...otherPlatforms[index],groups:next.map(rule=>rule.group).filter(Boolean),ruleIds:next.map(rule=>rule.id)}
   onPlatformsChange(otherPlatforms)
  }} /></>
 }
 return <section className='min-w-0 space-y-4 sm:col-span-2 lg:col-span-3' aria-label={t('Platform partitions')}>
  <div className='flex flex-wrap items-center justify-between gap-3'><div className='min-w-0 flex-1'><h3 className='font-semibold'>{t('Platform partitions')}</h3><p className='text-muted-foreground mt-1 text-xs leading-5'>{t('Customize platform names and select groups and models within each platform.')}</p></div><Button type='button' variant='outline' onClick={()=>onPlatformsChange([...platforms,{id:crypto.randomUUID(),name:'',groups:[]}])}>{t('Add platform')}</Button></div>
  {platforms.map((platform,index)=><section key={platform.id??index} className='min-w-0 space-y-4 rounded-xl border p-4' aria-label={t('Platform settings {{index}}',{index:index+1})}>
   <div className='flex flex-wrap items-end justify-between gap-3'>
    <label className='min-w-0 flex-1 space-y-2 text-sm'><span>{t('Platform name')}</span><Input maxLength={100} value={platform.name} onChange={e=>update(index,{name:e.target.value})} placeholder={t('For example: OpenAI, Anthropic')} /></label>
    <div className='flex flex-wrap gap-2'><Button type='button' variant='outline' disabled={index===0} aria-label={t('Move platform up')} onClick={()=>move(index,-1)}>↑</Button><Button type='button' variant='outline' disabled={index===platforms.length-1} aria-label={t('Move platform down')} onClick={()=>move(index,1)}>↓</Button><Button type='button' variant='outline' onClick={()=>onPlatformsChange(platforms.filter((_,i)=>i!==index))}>{t('Delete platform')}</Button></div>
   </div>
   {picker(index)}
   {rules.some(rule=>!assigned.has(rule.id)&&rule.group)&&<div className='flex flex-wrap gap-2'><span className='text-muted-foreground w-full text-xs'>{t('Move an unassigned group into this platform')}</span>{rules.filter(rule=>rule.group&&!assigned.has(rule.id)).map(rule=><Button type='button' size='sm' variant='outline' key={rule.id} onClick={()=>update(index,{groups:[...platform.groups,rule.group],ruleIds:[...idsFor(platform),rule.id]})}>{rule.group} ＋</Button>)}</div>}
  </section>)}
  <section className='min-w-0 space-y-3 rounded-xl border border-dashed p-4'><h4 className='text-sm font-medium'>{t('Other')}</h4><p className='text-muted-foreground text-xs'>{t('Unassigned groups appear under Other. Deleting a platform keeps its groups and model choices.')}</p>{picker(null)}</section>
 </section>
}
