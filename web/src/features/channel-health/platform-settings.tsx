import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
export type HealthPlatform = { id?: string; name: string; groups: string[] }

type Group = { name: string; label: string; models: string[] }
type Props = { groups: Group[]; displayModels: Record<string,string>; onDisplayModelsChange: (value: Record<string,string>) => void; platforms: HealthPlatform[]; onPlatformsChange: (value: HealthPlatform[]) => void }
export function PlatformSettings({groups,displayModels,onDisplayModelsChange,platforms,onPlatformsChange}: Props) {
 const {t}=useTranslation()
 const patch=(index:number,value:Partial<HealthPlatform>)=>onPlatformsChange(platforms.map((item,i)=>i===index?{...item,...value}:item))
 const assigned=new Map<string,string>()
 for(const platform of platforms)for(const group of platform.groups)assigned.set(group,platform.name)
 const changeGroup=(group:string,name:string)=>onPlatformsChange(platforms.map(item=>({...item,groups:name===item.name?[...new Set([...item.groups,group])]:item.groups.filter(value=>value!==group)})))
 return <section className='min-w-0 space-y-4 sm:col-span-2 lg:col-span-3' aria-label={t('Group display settings')}>
  <div><h3 className='font-semibold'>{t('Group display settings')}</h3><p className='text-muted-foreground mt-1 text-xs'>{t('All available groups are included automatically. Set a display model name and platform for each group.')}</p></div>
  <div className='flex flex-wrap gap-2'>{platforms.map((item,index)=><div key={item.id??item.name} className='flex items-center gap-1 rounded-lg border px-2 py-1'><Input aria-label={t('Platform name')} className='h-8 w-32' value={item.name} onChange={e=>patch(index,{name:e.target.value})}/><Button type='button' size='sm' variant='ghost' aria-label={t('Delete platform')} onClick={()=>onPlatformsChange(platforms.filter((_,i)=>i!==index))}>×</Button></div>)}<Button type='button' variant='outline' onClick={()=>onPlatformsChange([...platforms,{id:crypto.randomUUID(),name:'',groups:[]}])}>{t('Add platform')}</Button></div>
  <div className='space-y-2'>{groups.map(group=><div key={group.name} className='grid min-w-0 gap-2 rounded-lg border p-3 sm:grid-cols-[minmax(9rem,1fr)_minmax(8rem,.8fr)_minmax(10rem,1.2fr)] sm:items-center'>
   <strong className='break-words text-sm'>{group.name}</strong>
   <Select value={assigned.get(group.name)??'other'} onValueChange={value=>changeGroup(group.name,value==='other'?'':value??'')}><SelectTrigger aria-label={`${t('Platform for')} ${group.name}`}><SelectValue>{assigned.get(group.name)??t('Other')}</SelectValue></SelectTrigger><SelectContent><SelectItem value='other'>{t('Other')}</SelectItem>{platforms.filter(item=>item.name.trim()).map(item=><SelectItem key={item.id??item.name} value={item.name}>{item.name}</SelectItem>)}</SelectContent></Select>
   <Input aria-label={`${t('Display model for')} ${group.name}`} list={`display-models-${group.name}`} value={displayModels[group.name]??''} placeholder={t('Display model')} onChange={e=>onDisplayModelsChange({...displayModels,[group.name]:e.target.value})}/><datalist id={`display-models-${group.name}`}>{group.models.map(model=><option key={model} value={model}/>)}</datalist>
  </div>)}</div>
 </section>
}
