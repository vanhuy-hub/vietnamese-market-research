import type { MarketIndicatorSummary } from '../types/market'

export const DEFAULT_MARKET_INDICATOR_CODE = 'active_enterprises'

export function preferredMarketIndicatorCode(
  indicators: MarketIndicatorSummary[],
): string {
  return (
    indicators.find(
      (indicator) => indicator.code === DEFAULT_MARKET_INDICATOR_CODE,
    )?.code ??
    indicators[0]?.code ??
    ''
  )
}
