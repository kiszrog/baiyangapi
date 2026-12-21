import { useState } from 'react'
import { Link } from '@tanstack/react-router'
import { ArrowUpRight, Check, Copy, KeyRound, Plug, Sparkles, Moon, Sun, Star, Layers, BookOpen, LayoutDashboard } from 'lucide-react'
import { StatusHero } from './status-hero'

export function IntegrationHome() {
  const [protocol, setProtocol] = useState<'chat' | 'responses'>('chat')
  const [copied, setCopied] = useState(false)
  const [copyError, setCopyError] = useState(false)
  const endpoint = protocol === 'chat' ? '/v1/chat/completions' : '/v1/responses'
  const origin = typeof window === 'undefined' ? 'https://api.baiyangzz.cn' : window.location.origin
  const body = protocol === 'chat'
    ? '{"model":"YOUR_MODEL","messages":[{"role":"user","content":"你好"}]}'
    : '{"model":"YOUR_MODEL","input":"你好"}'
  const example = `curl ${origin}${endpoint} \\\n  -H "Authorization: Bearer YOUR_API_KEY" \\\n  -H "Content-Type: application/json" \\\n  -d '${body}'`
  async function copyExample() {
    try {
      await navigator.clipboard.writeText(example)
      setCopied(true)
      setCopyError(false)
      window.setTimeout(() => setCopied(false), 1800)
    } catch { setCopyError(true) }
  }
  const steps = [
    { number: '01', title: '创建密钥', text: '登录控制台，创建并管理你的 API Key。', icon: KeyRound },
    { number: '02', title: '连接应用', text: '按文档填写接口地址，选择适合的可用模型。', icon: Plug },
    { number: '03', title: '开始创作', text: '发起调用，随时查看用量与消费记录。', icon: Sparkles },
  ]
  return (
    <main className='integration-home'>
      <StatusHero />
      <section className='welcome-shortcuts' aria-labelledby='shortcuts-heading'>
        <div className='welcome-section-title'><h2 id='shortcuts-heading'>从这里，开始你的灵感</h2><span>常用入口</span></div>
        <div className='welcome-entry-grid'>
          <Link className='welcome-entry' to='/pricing'><Layers size={25} strokeWidth={1.5}/><ArrowUpRight className='welcome-entry-arrow' size={15}/><h3>模型广场</h3><p>查找模型与定价</p></Link>
          <a className='welcome-entry' href='/docs'><BookOpen size={25} strokeWidth={1.5}/><ArrowUpRight className='welcome-entry-arrow' size={15}/><h3>开发文档</h3><p>查看 API 调用文档</p></a>
          <Link className='welcome-entry' to='/dashboard'><LayoutDashboard size={25} strokeWidth={1.5}/><ArrowUpRight className='welcome-entry-arrow' size={15}/><h3>控制台</h3><p>管理用量与密钥</p></Link>
          <Link className='welcome-entry' to='/intelligence-monitor'><svg className='welcome-iq-icon' width='25' height='25' viewBox='0 0 25 25' fill='none' aria-hidden='true'><text x='12.5' y='18.5' textAnchor='middle' fill='currentColor' fontFamily='Arial, sans-serif' fontSize='19' fontWeight='700' letterSpacing='-1'>IQ</text></svg><ArrowUpRight className='welcome-entry-arrow' size={15}/><h3>智商检测</h3><p>查看模型检测与表现</p></Link>
        </div>
      </section>
      <section className='integration-panel' aria-labelledby='integration-heading'>
        <div className='integration-intro'>
          <div>
            <p className='integration-eyebrow'>A SOFTER WAY TO BUILD</p>
            <h2 id='integration-heading'>把复杂接入，<br className='integration-mobile-break' />变得简单一点。</h2>
            <p className='integration-description'>沿用熟悉的 API 协议，管理密钥、用量和成本，<br />让你的注意力回到真正想做的事。</p>
          </div>
          <div className='integration-ornament' aria-hidden='true'>
            <Moon className='integration-ornament-main ornament-dark' size={54} strokeWidth={1.2} />
            <Sun className='integration-ornament-main ornament-light' size={54} strokeWidth={1.2} />
            <Star className='integration-star' size={16} />
            <span className='integration-orbit' />
          </div>
        </div>
        <div className='integration-steps'>
          {steps.map(step => <article key={step.number} className='integration-step'>
            <div className='integration-step-number'><span>{step.number}</span><step.icon size={17} strokeWidth={1.5} /></div>
            <h2>{step.title}</h2><p>{step.text}</p>
          </article>)}
        </div>
        <div className='integration-apps'>
          <p>也可以在熟悉的应用里使用</p>
          <div>
            <a href='https://cherry-ai.com' target='_blank' rel='noopener noreferrer'>Cherry Studio <ArrowUpRight size={14} /></a>
            <a href='https://ccswitch.io' target='_blank' rel='noopener noreferrer'>CC Switch <ArrowUpRight size={14} /></a>
          </div>
        </div>
      </section>
      <details className='integration-code'>
        <summary><span><strong>想直接写代码？</strong><span className='integration-code-subtitle'>展开查看兼容接口示例</span></span><span className='integration-expand' aria-hidden='true'>＋</span></summary>
        <div className='integration-code-content'>
          <div className='integration-tabs' role='tablist' aria-label='接口协议'>
            <button id='chat-tab' role='tab' aria-selected={protocol === 'chat'} aria-controls='integration-code-panel' onClick={() => {setProtocol('chat'); setCopied(false)}}>Chat</button>
            <button id='responses-tab' role='tab' aria-selected={protocol === 'responses'} aria-controls='integration-code-panel' onClick={() => {setProtocol('responses'); setCopied(false)}}>Responses</button>
          </div>
          <div id='integration-code-panel' role='tabpanel' aria-labelledby={protocol === 'chat' ? 'chat-tab' : 'responses-tab'}>
            <div className='integration-code-toolbar'><code>POST {endpoint}</code><button onClick={copyExample}>{copied ? <Check size={15} /> : <Copy size={15} />}{copied ? '已复制' : '复制示例'}</button></div>
            <pre><code>{example}</code></pre>
          </div>
          <p className='integration-code-note' role='status'>{copyError ? '复制失败，请在代码框中手动选择复制。' : '请将占位符替换为自己的密钥和可用模型。此处只展示示例，不发起请求。'}</p>
        </div>
      </details>
      <section className='inspiration-cta' aria-labelledby='inspiration-heading'>
        <p className='inspiration-eyebrow'>你的灵感，我们连接</p>
        <h2 id='inspiration-heading'>把下一个想法，<wbr />变成现实。</h2>
        <p className='inspiration-description'>模型已经就绪，只差你的灵感。</p>
        <div className='inspiration-actions'>
          <Link className='inspiration-console' to='/dashboard'>进入控制台 <ArrowUpRight size={16} /></Link>
          <Link className='inspiration-pricing' to='/pricing'>查看模型与价格 <ArrowUpRight size={16} /></Link>
        </div>
      </section>
    </main>
  )
}
