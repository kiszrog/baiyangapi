import { cleanup, render, screen, fireEvent } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ChannelHealth } from './index'
import { api } from '@/lib/api'
import userEvent from '@testing-library/user-event'

const state = vi.hoisted(() => ({ data: {} as Record<string, unknown>, error: false, pending: false, root: false }))
vi.mock('@tanstack/react-query', async importOriginal => ({ ...await importOriginal<typeof import('@tanstack/react-query')>(),useQuery: () => ({ data: state.data, isError: state.error, isPending: state.pending, isFetching: false, refetch: vi.fn() }) }))
vi.mock('react-i18next', () => ({ useTranslation: () => ({ t: (s: string) => s, i18n: { language: 'en', resolvedLanguage: 'en' } }) }))
vi.mock('@/components/layout/components/public-header', () => ({ PublicHeader: () => <header>Site navigation</header> }))
vi.mock('@/stores/auth-store', () => ({ useAuthStore: (selector: (s: unknown) => boolean) => selector({ auth: { user: state.root ? { role: 100 } : null } }) }))
vi.mock('@/lib/api', () => ({ api: { get: vi.fn(), put: vi.fn() } }))
vi.mock('@/components/empty-state', () => ({ EmptyState: (p: { title: string; description?: string }) => <div>{p.title}<p>{p.description}</p></div> }))

afterEach(() => { cleanup();state.error=false;state.pending=false;state.root=false })
describe('Channel health public page', () => {
 it('shows an honest empty state without invented cards', () => {
  state.data={ enabled:true,refresh_seconds:60,rows:[],groups:[] }
  render(<ChannelHealth />)
  expect(screen.getByText('No channel health data')).toBeTruthy()
  expect(document.querySelectorAll('.health-card')).toHaveLength(0)
 })
 it('renders independent group/model cards, timeline and missing metric markers', () => {
  const metric={success_rate:100,ttft_ms:1500,duration_ms:3000,cache_rate:null,status:'healthy'}
  const buckets=Array.from({length:24},(_,i)=>({...metric,start:180000+i*3600}))
  state.data={enabled:true,refresh_seconds:60,updated_at:200000,groups:[{name:'a',label:'Group A',ratio:1},{name:'b',label:'Group B',ratio:2}],rows:[{...metric,group:'a',model:'same-model',last_seen:199000,buckets},{...metric,success_rate:0,status:'critical',group:'b',model:'same-model',last_seen:199000,buckets}]}
  render(<ChannelHealth />)
  expect(screen.getAllByText('same-model')).toHaveLength(2)
  expect([...document.querySelectorAll('.health-card h2')].map(e=>e.textContent)).toEqual(['a','b'])
  expect(screen.queryByText('Group A')).toBeNull();expect(screen.queryByText('Group B')).toBeNull()
  expect(document.querySelectorAll('.health-card')).toHaveLength(2)
  expect(document.querySelectorAll('.health-segment')).toHaveLength(48)
  expect(screen.queryByText(/Average duration/)).toBeNull()
  expect(screen.queryByText(/Last request/)).toBeNull()
  expect(screen.getByText('100%')).toBeTruthy();expect(screen.getByText('0%')).toBeTruthy()
  expect(screen.getAllByText('—').length).toBeGreaterThan(0)
  expect(screen.queryByText('Monitor settings')).toBeNull()
  fireEvent.change(screen.getByLabelText('Search models'),{target:{value:'not-present'}})
  expect(document.querySelectorAll('.health-card')).toHaveLength(0)
 })
 it('keeps previous cards visible when the current refresh fails', () => {
  state.error=true
  state.data={enabled:true,refresh_seconds:3600,rows:[{group:'cached',model:'same',success_rate:100,ttft_ms:1000,cache_rate:50,status:'healthy',last_seen:1,buckets:[]}],groups:[]}
  render(<ChannelHealth />)
  expect(screen.getByRole('alert')).toBeTruthy()
  expect(document.querySelectorAll('.health-card')).toHaveLength(1)
 })
})


const catalog={success:true,usable_group:{default:'Default group',vip:'VIP group'},data:[{model_name:'same',enable_groups:['default']},{model_name:'other',enable_groups:['default','vip']}]}
function mockSettings(config: Record<string,unknown>) {
 vi.mocked(api.get).mockImplementation(async url=>({data:url==='/api/pricing'?catalog:{success:true,data:config}}))
 vi.mocked(api.put).mockResolvedValue({data:{success:true}})
}
it('loads existing site groups and lets each group select its own models',async()=>{
 const user=userEvent.setup();state.root=true;state.data={enabled:true,refresh_seconds:60,rows:[],groups:[]}
 mockSettings({enabled:true,refresh_seconds:60,minimum_samples:1,healthy_rate:95,warning_rate:80,groups:[],models:[],group_models:{}})
 render(<ChannelHealth />);await user.click(screen.getByText('Monitor settings'));await screen.findByText('Add group rule')
 expect(api.get).toHaveBeenCalledWith('/api/pricing')
 await user.click(screen.getByText('Add group rule'))
 await user.click(screen.getAllByRole('combobox',{name:'Group name'})[0])
 await user.click(await screen.findByRole('option',{name:'default'}))
 await user.click(screen.getByRole('checkbox',{name:'All models in this group'}))
 await user.click(screen.getByRole('checkbox',{name:'other'}))
 await user.click(screen.getByText('Add group rule'))
 await user.click(screen.getAllByRole('combobox',{name:'Group name'})[1])
 await user.click(await screen.findByRole('option',{name:'vip'}))
 await user.click(screen.getByText('Save'))
 await vi.waitFor(()=>expect(api.put).toHaveBeenCalledWith('/api/channel-health/config',expect.objectContaining({group_models:{default:['same'],vip:[]}})))
})
it('preserves selected unavailable models, supports search and removing rules',async()=>{
 const user=userEvent.setup();state.root=true;state.data={enabled:true,refresh_seconds:60,rows:[],groups:[]}
 mockSettings({enabled:true,refresh_seconds:60,minimum_samples:1,healthy_rate:95,warning_rate:80,groups:[],models:[],group_models:{default:['same','retired']}})
 render(<ChannelHealth />);await user.click(screen.getByText('Monitor settings'));await screen.findByText('Add group rule')
 expect(screen.getByRole('checkbox',{name:/retired/})).toBeChecked()
 await user.type(screen.getByLabelText('Search models in this group'),'retired')
 expect(screen.queryByRole('checkbox',{name:'same'})).toBeNull()
 await user.click(screen.getByLabelText('Remove group rule'));await user.click(screen.getByText('Save'))
 await vi.waitFor(()=>expect(api.put).toHaveBeenCalledWith('/api/channel-health/config',expect.objectContaining({group_models:{}})))
})
it('does not interpret an empty custom model selection as all models',async()=>{
 const user=userEvent.setup();state.root=true;state.data={enabled:true,refresh_seconds:60,rows:[],groups:[]}
 mockSettings({enabled:true,refresh_seconds:60,minimum_samples:1,healthy_rate:95,warning_rate:80,groups:[],models:[],group_models:{default:['same']}})
 render(<ChannelHealth />);await user.click(screen.getByText('Monitor settings'));await screen.findByText('Add group rule')
 await user.click(screen.getByRole('checkbox',{name:'same'}));const count=vi.mocked(api.put).mock.calls.length
 await user.click(screen.getByText('Save'));expect(vi.mocked(api.put).mock.calls.length).toBe(count)
})

it('collapses each rule independently without losing model selections or adding batch actions',async()=>{
 const user=userEvent.setup();state.root=true;state.data={enabled:true,refresh_seconds:60,rows:[],groups:[]}
 mockSettings({enabled:true,refresh_seconds:60,minimum_samples:1,healthy_rate:95,warning_rate:80,groups:[],models:[],group_models:{default:['same'],vip:['other']}})
 render(<ChannelHealth />);await user.click(screen.getByText('Monitor settings'));await screen.findByText('Add group rule')
 const first=screen.getByRole('button',{name:'Toggle group rule: default'}),second=screen.getByRole('button',{name:'Toggle group rule: vip'})
 expect(first).toHaveAttribute('aria-expanded','true');expect(second).toHaveAttribute('aria-expanded','false')
 await user.click(first);expect(first).toHaveAttribute('aria-expanded','false');expect(second).toHaveAttribute('aria-expanded','false')
 await user.click(second);expect(second).toHaveAttribute('aria-expanded','true');expect(first).toHaveAttribute('aria-expanded','false')
 await user.click(first);expect(screen.getByRole('checkbox',{name:'same'})).toBeChecked()
 await user.click(screen.getByText('Add group rule'));expect(screen.getByRole('button',{name:'Toggle group rule: New group'})).toHaveAttribute('aria-expanded','true')
 expect(screen.queryByRole('button',{name:'Expand all'})).toBeNull();expect(screen.queryByRole('button',{name:'Collapse all'})).toBeNull()
 await user.click(screen.getAllByLabelText('Remove group rule')[2]);await user.click(screen.getByText('Save'))
 await vi.waitFor(()=>expect(api.put).toHaveBeenCalledWith('/api/channel-health/config',expect.objectContaining({group_models:{default:['same'],vip:['other']}})))
})

it('restores and saves explicit group order including numeric group identifiers',async()=>{
 const user=userEvent.setup();state.root=true;state.data={enabled:true,refresh_seconds:60,rows:[],groups:[]}
 mockSettings({enabled:true,refresh_seconds:60,minimum_samples:1,healthy_rate:95,warning_rate:80,groups:[],models:[],group_models:{'2':['other'],default:['same'],vip:['other']},group_order:['vip','2','default']})
 render(<ChannelHealth />);await user.click(screen.getByText('Monitor settings'));await screen.findByText('Add group rule')
 expect(screen.getAllByRole('button',{name:/Toggle group rule:/}).map(e=>e.getAttribute('aria-label'))).toEqual(['Toggle group rule: vip','Toggle group rule: 2','Toggle group rule: default'])
 await user.click(screen.getByText('Save'))
 await vi.waitFor(()=>expect(api.put).toHaveBeenCalledWith('/api/channel-health/config',expect.objectContaining({group_order:['vip','2','default']})))
})
it('reorders groups through the drag handle and submits them with the existing Save button',async()=>{
 const user=userEvent.setup();state.root=true;state.data={enabled:true,refresh_seconds:60,rows:[],groups:[]}
 mockSettings({enabled:true,refresh_seconds:60,minimum_samples:1,healthy_rate:95,warning_rate:80,groups:[],models:[],group_models:{default:['same'],vip:['other']},group_order:['default','vip']})
 render(<ChannelHealth />);await user.click(screen.getByText('Monitor settings'));await screen.findByText('Add group rule')
 const before=vi.mocked(api.put).mock.calls.length
 const handle=screen.getAllByRole('button',{name:'Drag {{group}} to reorder'})[0]
 handle.focus();await user.keyboard('{ArrowUp}')
 expect(screen.getAllByRole('button',{name:/Toggle group rule:/}).map(e=>e.getAttribute('aria-label'))).toEqual(['Toggle group rule: default','Toggle group rule: vip'])
 await user.keyboard('{ArrowDown}')
 expect(screen.getAllByRole('button',{name:/Toggle group rule:/}).map(e=>e.getAttribute('aria-label'))).toEqual(['Toggle group rule: vip','Toggle group rule: default'])
 expect(screen.getByRole('button',{name:'Toggle group rule: default'})).toHaveAttribute('aria-expanded','true')
 expect(screen.getByRole('button',{name:'Toggle group rule: vip'})).toHaveAttribute('aria-expanded','false')
 expect(document.activeElement).toBe(handle)
 expect(vi.mocked(api.put).mock.calls.length).toBe(before)
 expect(screen.queryByRole('button',{name:/Move group .* (up|down)/})).toBeNull()
 expect(screen.queryByRole('button',{name:'Save order'})).toBeNull()
 await user.click(screen.getByRole('button',{name:'Save'}))
 await vi.waitFor(()=>expect(api.put).toHaveBeenLastCalledWith('/api/channel-health/config',expect.objectContaining({group_order:['vip','default'],group_models:{vip:['other'],default:['same']}})))
})
it('discards unsaved group ordering when settings are closed and reopened',async()=>{
 const user=userEvent.setup();state.root=true;state.data={enabled:true,refresh_seconds:60,rows:[],groups:[]}
 mockSettings({enabled:true,refresh_seconds:60,minimum_samples:1,healthy_rate:95,warning_rate:80,groups:[],models:[],group_models:{default:['same'],vip:['other']},group_order:['default','vip']})
 render(<ChannelHealth />);await user.click(screen.getByText('Monitor settings'));await screen.findByText('Add group rule')
 screen.getAllByRole('button',{name:'Drag {{group}} to reorder'})[0].focus();await user.keyboard('{ArrowDown}')
 await user.click(screen.getByRole('button',{name:'Close'}))
 await user.click(screen.getByText('Monitor settings'));await screen.findByText('Add group rule')
 expect(screen.getAllByRole('button',{name:/Toggle group rule:/}).map(e=>e.getAttribute('aria-label'))).toEqual(['Toggle group rule: default','Toggle group rule: vip'])
})
it('labels warning cards and history as unhealthy without relabeling insufficient data',()=>{
 const metric={success_rate:70,ttft_ms:null,duration_ms:null,cache_rate:null,status:'warning'}
 state.data={enabled:true,refresh_seconds:60,groups:[],rows:[{...metric,group:'a',model:'m',buckets:[{...metric,start:200000}]}]}
 render(<ChannelHealth />)
 expect(screen.getByText('Channel unhealthy')).toBeTruthy()
 expect(document.querySelector('.health-segment')?.getAttribute('aria-label')).toContain('Channel unhealthy')
})

 it('partitions cards by configured platforms and keeps unassigned rows under Other',()=>{
  const metric={success_rate:100,ttft_ms:1200,duration_ms:null,cache_rate:80,status:'healthy',last_seen:100,buckets:[]}
  state.data={enabled:true,refresh_seconds:60,platforms:[{name:'Anthropic',groups:['b']},{name:'OpenAI',groups:['a']}],rows:[{...metric,group:'a',model:'one'},{...metric,group:'b',model:'two'},{...metric,group:'c',model:'three'}]}
  render(<ChannelHealth />)
  expect(screen.getByRole('heading',{name:'b'})).toBeTruthy()
  fireEvent.click(screen.getByRole('button',{name:/OpenAI/}))
  expect(screen.queryByRole('heading',{name:'b'})).toBeNull()
  expect(screen.getByRole('heading',{name:'a'})).toBeTruthy()
  fireEvent.click(screen.getByRole('button',{name:/Other/}))
  expect(screen.getByRole('heading',{name:'c'})).toBeTruthy()
 })
 it('shows one card per group and switches its model metrics',()=>{
  const base={group:'shared',ttft_ms:null,cache_rate:null,buckets:[],status:'healthy'}
  state.data={enabled:true,rows:[{...base,model:'alpha',success_rate:99},{...base,model:'beta',success_rate:75}]}
  render(<ChannelHealth />)
  expect(document.querySelectorAll('.health-card')).toHaveLength(1)
  expect(screen.getByText('99%')).toBeTruthy()
  fireEvent.change(screen.getByRole('combobox',{name:'Model'}),{target:{value:'beta'}})
  expect(screen.getByText('75%')).toBeTruthy()
  expect(screen.queryByText('99%')).toBeNull()
 })
 it('saves platform membership alongside unchanged model rules',async()=>{
  const user=userEvent.setup();state.root=true;state.data={enabled:true,refresh_seconds:60,rows:[]}
  mockSettings({enabled:true,refresh_seconds:60,minimum_samples:2,healthy_rate:80,warning_rate:50,groups:[],models:[],group_models:{default:['same'],vip:[]},platforms:[{name:'OpenAI',groups:['default']}]})
  render(<ChannelHealth />);await user.click(screen.getByText('Monitor settings'));await screen.findByLabelText('Platform name')
  await user.clear(screen.getByLabelText('Platform name'));await user.type(screen.getByLabelText('Platform name'),'Custom platform')
  await user.click(screen.getByText('Save'))
  await vi.waitFor(()=>expect(api.put).toHaveBeenCalledWith('/api/channel-health/config',expect.objectContaining({platforms:[{name:'Custom platform',groups:['default']}],group_models:{default:['same'],vip:[]}})))
 })
 it('deleting a platform retains its groups and model selections',async()=>{
  const user=userEvent.setup();state.root=true;state.data={enabled:true,refresh_seconds:60,rows:[]}
  mockSettings({enabled:true,refresh_seconds:60,minimum_samples:2,healthy_rate:80,warning_rate:50,groups:[],models:[],group_models:{default:['same']},platforms:[{name:'OpenAI',groups:['default']}]})
  render(<ChannelHealth />);await user.click(screen.getByText('Monitor settings'));await screen.findByText('Delete platform');await user.click(screen.getByText('Delete platform'));await user.click(screen.getByText('Save'))
  await vi.waitFor(()=>expect(api.put).toHaveBeenCalledWith('/api/channel-health/config',expect.objectContaining({platforms:[],group_models:{default:['same']}})))
 })

it('opens hourly text details and dismisses on outside click', async()=>{
 const user=userEvent.setup()
 const metric={success_rate:75,ttft_ms:1200,duration_ms:2000,cache_rate:50,status:'warning',sample_count:4,success_count:3,failure_count:1}
 state.data={enabled:true,refresh_seconds:60,rows:[{...metric,group:'details',model:'same',last_seen:200000,latest_request_at:200000,buckets:[{...metric,start:196400}]}],groups:[]}
 render(<ChannelHealth />)
 expect(screen.getByText('First token latency')).toBeTruthy()
 expect(screen.queryByText('Valid samples')).toBeNull()
 expect(screen.queryByText('Snapshot hour')).toBeNull()
 expect(screen.queryByText('Samples use existing logs only; up to 3 positive samples from the latest 10 requests.')).toBeNull()
 expect(screen.getByText('Cache read rate')).toBeTruthy()
 const trigger=document.querySelector('.health-segment') as HTMLElement
 trigger.focus();await user.keyboard('{Enter}')
 expect(screen.queryByText('All requests in this hour; retries are deduplicated.')).toBeNull()
 await user.click(trigger)
 expect(await screen.findByText('All requests in this hour; retries are deduplicated.')).toBeTruthy()
 expect(screen.getByText('First token P50').nextElementSibling).toHaveTextContent('1.2s')
 expect(screen.getByText('First token P50').closest('dl')).toHaveTextContent('75%')
 await user.keyboard('{Escape}')
 expect(screen.getByText('All requests in this hour; retries are deduplicated.')).toBeTruthy()
 await user.click(screen.getByText('Channel health'))
 await vi.waitFor(()=>expect(screen.queryByText('All requests in this hour; retries are deduplicated.')).toBeNull())
})
