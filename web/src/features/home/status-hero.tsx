import { Link } from '@tanstack/react-router'
import { ArrowRight } from 'lucide-react'

export function StatusHero() {
  return (
    <section className='status-hero' aria-labelledby='welcome-heading'>
      <div className='status-hero-bg' aria-hidden='true' />
      <div className='status-hero-grid'>
        <div className='status-copy'>
          <h1 id='welcome-heading'>一个 Key，接入多种模型。</h1>
          <p className='status-description'>兼容 OpenAI 协议，在控制台管理密钥与用量。</p>
          <div className='status-actions'>
            <Link to='/dashboard' className='status-primary'>进入控制台 <ArrowRight size={16} /></Link>
            <Link to='/pricing' className='status-secondary'>查看模型与价格</Link>
          </div>
          <ul className='status-trust'><li>OpenAI 兼容</li><li>按量计费</li><li>用量实时可查</li></ul>
        </div>
      </div>
    </section>
  )
}
