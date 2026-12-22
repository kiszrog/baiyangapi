import { cleanup, render, screen, fireEvent } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import userEvent from '@testing-library/user-event'
import { ChannelHealth } from './index'
import { api } from '@/lib/api'

const state = vi.hoisted(() => ({ data: {} as Record<string, unknown>, error: false, pending: false, root: false }))
vi.mock('@tanstack/react-query', async importOriginal => ({ ...await importOriginal<typeof import('@tanstack/react-query')>(), useQuery: () => ({ data: state.data, isError: state.error, isPending: state.pending, isFetching: false, refetch: vi.fn() }) }))
vi.mock('react-i18next', () => ({ useTranslation: () => ({ t: (s: string) => s, i18n: { language: 'en', resolvedLanguage: 'en' } }) }))
vi.mock('@/components/layout/components/public-header', () => ({ PublicHeader: () => <header>Site navigation</header> }))
vi.mock('@/stores/auth-store', () => ({ useAuthStore: (selector: (s: unknown) => boolean) => selector({ auth: { user: state.root ? { role: 100 } : null } }) }))
vi.mock('@/lib/api', () => ({ api: { get: vi.fn(), put: vi.fn() } }))
vi.mock('@/components/empty-state', () => ({ EmptyState: (p: { title: string; description?: string }) => <div>{p.title}<p>{p.description}</p></div> }))
afterEach(() => { cleanup(); state.error=false; state.pending=false; state.root=false; vi.clearAllMocks() })

const metric={success_rate:92,ttft_ms:1200,duration_ms:3000,cache_rate:75,status:'healthy',sample_count:12,success_count:11,failure_count:1,last_seen:200000}
const row=(group:string,model:string,extra:Record<string,unknown>={})=>({...metric,group,model,buckets:[{...metric,start:196400}],...extra})
const pricing={usable_group:{default:'Default group',vip:'VIP group'},data:[{model_name:'same',enable_groups:['default']},{model_name:'other',enable_groups:['vip']} ]}
function mockSettings(config:Record<string,unknown>) {
 vi.mocked(api.get).mockImplementation(async url=>({data:url==='/api/pricing'?pricing:{success:true,data:config}}))
 vi.mocked(api.put).mockResolvedValue({data:{success:true}})
}

describe('Channel health public page',()=>{
 it('shows an honest empty state with no group catalog',()=>{
  state.data={enabled:true,rows:[],groups:[],platforms:[]}
  render(<ChannelHealth />)
  expect(screen.getByText('No channel health data')).toBeTruthy()
  expect(document.querySelectorAll('.health-card')).toHaveLength(0)
 })
 it('shows every current group once, even when there is no request history',()=>{
  state.data={enabled:true,groups:[{name:'quiet',label:'quiet',ratio:1,display_model:'quiet-v1'}],rows:[],platforms:[]}
  render(<ChannelHealth />)
  expect(screen.getByRole('heading',{name:'quiet'})).toBeTruthy()
  expect(screen.getByText('Insufficient data')).toBeTruthy()
  expect(screen.getByText('quiet-v1')).toBeTruthy()
  expect(document.querySelectorAll('.health-segment')).toHaveLength(24)
  expect(document.querySelectorAll('.health-segment.health-unknown')).toHaveLength(24)
 })
 it('filters by the selected platform and groups all model metrics into one card',()=>{
  state.data={enabled:true,platforms:[{name:'OpenAI',groups:['a']},{name:'Anthropic',groups:['b']}],groups:[{name:'a',label:'a',ratio:0.5},{name:'b',label:'b',ratio:1}],rows:[row('a','one'),row('a','two'),row('b','claude'),row('c','other')]}
  render(<ChannelHealth />)
  expect(document.querySelectorAll('.health-card')).toHaveLength(1)
  expect(screen.getByRole('heading',{name:'a'})).toBeTruthy()
  expect(screen.getAllByText('OpenAI').length).toBeGreaterThan(1)
  expect(screen.getByText('×0.5')).toBeTruthy()
  expect(screen.getByText('one')).toBeTruthy()
  fireEvent.click(screen.getByRole('button',{name:/Anthropic/}))
  expect(screen.queryByRole('heading',{name:'a'})).toBeNull()
  expect(screen.getByRole('heading',{name:'b'})).toBeTruthy()
  fireEvent.click(screen.getByRole('button',{name:/Other/}))
  expect(screen.getByRole('heading',{name:'c'})).toBeTruthy()
 })
 it('keeps existing cards visible when current statistics fail to load',()=>{
  state.error=true;state.data={enabled:true,rows:[row('cached','same')],groups:[]}
  render(<ChannelHealth />)
  expect(screen.getByRole('alert')).toBeTruthy()
  expect(document.querySelectorAll('.health-card')).toHaveLength(1)
 })
 it('renders cache, success, first-token latency and hourly history',async()=>{
  const user=userEvent.setup();state.data={enabled:true,rows:[row('a','gpt')],groups:[]}
  render(<ChannelHealth />)
  expect(screen.getByText('75%')).toBeTruthy();expect(screen.getByText('92%')).toBeTruthy();expect(screen.getByText('1.2s')).toBeTruthy()
  const trigger=document.querySelector('.health-segment') as HTMLElement
  await user.click(trigger)
  expect(await screen.findByText('All requests in this hour; retries are deduplicated.')).toBeTruthy()
  expect(screen.getByText('First token latency').nextElementSibling).toHaveTextContent('1.2s')
 })
})

describe('Channel health display settings',()=>{
 it('loads all current groups and saves display labels separately from the metrics',async()=>{
  const user=userEvent.setup();state.root=true;state.data={enabled:true,rows:[],groups:[]}
  mockSettings({enabled:true,refresh_seconds:60,minimum_samples:5,healthy_rate:95,warning_rate:80,groups:[],models:[],group_models:{},display_models:{},platforms:[{name:'OpenAI',groups:['default']}]})
  render(<ChannelHealth />);await user.click(screen.getByText('Monitor settings'))
  await user.type(await screen.findByLabelText('Display model for default'),'gpt-custom')
  await user.click(screen.getByText('Save'))
  await vi.waitFor(()=>expect(api.put).toHaveBeenCalledWith('/api/channel-health/config',expect.objectContaining({group_models:{},display_models:{default:'gpt-custom'},platforms:[{name:'OpenAI',groups:['default']}]})))
 })
 it("places a removed platform groups under Other",async()=>{
  const user=userEvent.setup();state.root=true;state.data={enabled:true,rows:[],groups:[]}
  mockSettings({enabled:true,refresh_seconds:60,minimum_samples:5,healthy_rate:95,warning_rate:80,groups:[],models:[],group_models:{},display_models:{default:'gpt'},platforms:[{name:'OpenAI',groups:['default']}]})
  render(<ChannelHealth />);await user.click(screen.getByText('Monitor settings'));await screen.findByLabelText('Platform name')
  await user.click(screen.getByLabelText('Delete platform'));await user.click(screen.getByText('Save'))
  await vi.waitFor(()=>expect(api.put).toHaveBeenCalledWith('/api/channel-health/config',expect.objectContaining({platforms:[],display_models:{default:'gpt'}})))
 })
})
