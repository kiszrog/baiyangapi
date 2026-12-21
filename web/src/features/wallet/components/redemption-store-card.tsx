import './redemption-store-card.css'

function ExternalArrow() {
  return (
    <svg width='14' height='14' viewBox='0 0 24 24' fill='none' stroke='currentColor' strokeWidth='1.7' strokeLinecap='round' strokeLinejoin='round' aria-hidden='true'>
      <path d='M7 17 17 7M7 7h10v10' />
    </svg>
  )
}

export function RedemptionStoreCard() {
  return (
    <section id='wallet-redemption-store' aria-labelledby='wallet-store-title'>
      <div>
        <div className='wallet-store-eyebrow'>REDEMPTION STORE</div>
        <h2 id='wallet-store-title'>云猫兑换码商铺</h2>
        <p className='wallet-store-flow'>购买 → 返回查看兑换码 → 回钱包兑换</p>
      </div>
      <div className='wallet-store-actions'>
        <a className='wallet-store-open' href='https://catfk.com/shop/baiyangzz' target='_blank' rel='noopener noreferrer'>
          打开店铺<ExternalArrow />
        </a>
        <a className='wallet-store-order' href='https://catfk.com/order' target='_blank' rel='noopener noreferrer'>
          订单查询<ExternalArrow />
        </a>
      </div>
    </section>
  )
}
