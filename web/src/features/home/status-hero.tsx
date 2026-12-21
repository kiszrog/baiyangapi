import { useEffect, useState } from 'react'
import { Link } from '@tanstack/react-router'
import { ArrowRight } from 'lucide-react'

// Mirrors the subset of /intelligence-monitor/api/state that the hero reads.
type TestStatus = 'passed' | 'invalid' | 'error' | string
type MonitorRun = {
  id: number
  status: TestStatus
  tests?: { candy?: { status?: TestStatus }; pelican?: { status?: TestStatus } }
}
type MonitorState = {
  server_time: number
  timeline: MonitorRun[]
  settings?: { next_run?: number; interval_minutes?: number }
}
type HeroStats = {
  models: number | null
  total: number
  candy: { passed: number; done: number }
  pelican: { passed: number; done: number }
  nextRunAt: number | null
  interval: number
}

const FINISHED = ['passed', 'invalid']

// Same rule as the monitor page: only passed/invalid results count; errors are excluded.
function passRate(timeline: MonitorRun[], key: 'candy' | 'pelican') {
  const done = timeline.filter(r => FINISHED.includes(r.tests?.[key]?.status ?? ''))
  return { passed: done.filter(r => r.tests?.[key]?.status === 'passed').length, done: done.length }
}

function useHeroStats() {
  const [stats, setStats] = useState<HeroStats | null>(null)
  const [failed, setFailed] = useState(false)
  useEffect(() => {
    let alive = true
    async function load() {
      try {
        const [stateRes, pricingRes] = await Promise.all([
          fetch('/intelligence-monitor/api/state', { credentials: 'same-origin' }),
          fetch('/api/pricing', { credentials: 'same-origin' }).catch(() => null),
        ])
        if (!stateRes.ok) throw new Error(String(stateRes.status))
        const state = (await stateRes.json()) as MonitorState
        let models: number | null = null
        if (pricingRes?.ok) {
          const pricing = await pricingRes.json()
          if (Array.isArray(pricing?.data)) models = pricing.data.length
        }
        const timeline = Array.isArray(state.timeline) ? state.timeline : []
        const offset = Date.now() / 1000 - state.server_time
        if (!alive) return
        setStats({
          models,
          total: timeline.length,
          candy: passRate(timeline, 'candy'),
          pelican: passRate(timeline, 'pelican'),
          nextRunAt: state.settings?.next_run ? state.settings.next_run + offset : null,
          interval: state.settings?.interval_minutes ?? 60,
        })
        setFailed(false)
      } catch {
        if (alive) setFailed(true)
      }
    }
    load()
    const timer = window.setInterval(load, 60_000)
    return () => { alive = false; window.clearInterval(timer) }
  }, [])
  return { stats, failed }
}

function useCountdown(target: number | null) {
  const [now, setNow] = useState(() => Date.now() / 1000)
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now() / 1000), 1000)
    return () => window.clearInterval(timer)
  }, [])
  if (!target) return '—'
  const left = Math.max(0, Math.round(target - now))
  if (left === 0) return '检测中'
  return `${String(Math.floor(left / 60)).padStart(2, '0')}:${String(left % 60).padStart(2, '0')}`
}

function CountUp({ value, decimals = 0 }: { value: number; decimals?: number }) {
  const [shown, setShown] = useState(0)
  useEffect(() => {
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) { setShown(value); return }
    let frame = 0
    const start = performance.now()
    const tick = (t: number) => {
      const k = Math.min(1, (t - start) / 1000)
      setShown(value * (1 - Math.pow(1 - k, 3)))
      if (k < 1) frame = requestAnimationFrame(tick)
    }
    frame = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(frame)
  }, [value])
  return <>{shown.toFixed(decimals)}</>
}

function RateCard({ label, rate }: { label: string; rate: { passed: number; done: number } | undefined }) {
  const pct = rate && rate.done ? (rate.passed / rate.done) * 100 : null
  return (
    <div className='status-stat'>
      <div className='status-value'>
        {pct === null ? '—' : <><CountUp value={pct} decimals={1} /><small>%</small></>}
      </div>
      <div className='status-label'>{label}</div>
      <div className='status-meter' aria-hidden='true'><i style={{ width: `${pct ?? 0}%` }} /></div>
    </div>
  )
}

export function StatusHero() {
  const { stats, failed } = useHeroStats()
  const countdown = useCountdown(stats?.nextRunAt ?? null)

  return (
    <section className='status-hero' aria-labelledby='welcome-heading'>
      <div className='status-hero-bg' aria-hidden='true' />
      <div className='status-hero-grid'>
        <div className='status-copy'>
          <p className='status-pill'>
            <span className={failed ? 'status-dot is-off' : 'status-dot'} aria-hidden='true' />
            {failed ? '检测数据暂不可用' : `服务运行中 · 每 ${stats?.interval ?? 60} 分钟自动检测`}
          </p>
          <h1 id='welcome-heading'>稳定接入，<br /><em>看得见</em>的模型质量。</h1>
          <p className='status-description'>一个 Key 调用所有模型，兼容 OpenAI 协议。<br />每一次检测结果都公开透明。</p>
          <div className='status-actions'>
            <Link to='/dashboard' className='status-primary'>进入控制台 <ArrowRight size={16} /></Link>
            <Link to='/pricing' className='status-secondary'>查看模型与价格</Link>
          </div>
          <ul className='status-trust'><li>OpenAI 兼容</li><li>按量计费</li><li>用量实时可查</li></ul>
        </div>

        <div className='status-panel' aria-label='过去 24 小时检测数据' aria-busy={!stats && !failed}>
          <div className='status-panel-head'>
            <strong>过去 24 小时</strong>
            <small>距下次检测 <span className='status-countdown'>{countdown}</span></small>
          </div>
          <div className='status-stats'>
            <div className='status-stat'>
              <div className='status-value'>{stats?.models == null ? '—' : <CountUp value={stats.models} />}</div>
              <div className='status-label'>可用模型</div>
            </div>
            <div className='status-stat'>
              <div className='status-value'>{stats ? <><CountUp value={stats.total} /><small>次</small></> : '—'}</div>
              <div className='status-label'>检测次数</div>
            </div>
            <RateCard label='糖果题通过率' rate={stats?.candy} />
            <RateCard label='鹈鹕题通过率' rate={stats?.pelican} />
          </div>
          <div className='status-panel-foot'>
            <span>数据来自智商检测</span>
            <Link to='/intelligence-monitor'>查看检测详情 <ArrowRight size={14} /></Link>
          </div>
        </div>
      </div>
    </section>
  )
}
