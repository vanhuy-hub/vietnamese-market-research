/**
 * Tóm tắt vị thế tương đối của địa phương trong cùng phiên bản địa giới.
 * Dữ liệu được tải độc lập để lỗi của API bổ trợ không làm hỏng trang hồ sơ.
 */
import { useEffect, useState } from 'react'

import { getMarketAreaHighlights } from '../api/marketApi'
import type {
  IndicatorSource,
  MarketHighlight,
  MarketHighlightsResult,
} from '../types/market'

interface MarketHighlightsSectionProps {
  areaID: number
  areaName: string
  year: number | null
}

const valueFormatter = new Intl.NumberFormat('vi-VN', {
  maximumFractionDigits: 2,
})

const percentileFormatter = new Intl.NumberFormat('vi-VN', {
  maximumFractionDigits: 1,
})

function isAbortError(error: unknown): boolean {
  return error instanceof DOMException && error.name === 'AbortError'
}

function assessmentLabel(assessment: MarketHighlight['assessment']): string {
  if (assessment === 'positive') return 'Tín hiệu tích cực'
  if (assessment === 'negative') return 'Điểm cần lưu ý'
  return 'Thông tin quy mô'
}

function sourceLabel(source: IndicatorSource): string {
  return source.data_origin === 'harmonized'
    ? 'Dữ liệu quy đổi địa giới'
    : 'Dữ liệu công bố trực tiếp'
}

function HighlightCard({ highlight }: { highlight: MarketHighlight }) {
  const position = highlight.relative_position

  return (
    <article
      className={`market-highlight-card market-highlight-${highlight.assessment}`}
    >
      <div className="market-highlight-topline">
        <span>{assessmentLabel(highlight.assessment)}</span>
        <span>
          {position.direction === 'high' ? 'Nhóm giá trị cao' : 'Nhóm giá trị thấp'}
        </span>
      </div>

      <h3>{highlight.indicator.name}</h3>
      <div className="market-highlight-value">
        <strong>{valueFormatter.format(highlight.value)}</strong>
        <span>{highlight.unit}</span>
      </div>

      <div className="market-highlight-rank">
        <strong>
          #{position.rank}/{position.compared_area_count}
        </strong>
        <span>
          Phân vị {percentileFormatter.format(position.percentile)}%
        </span>
      </div>

      <p>{highlight.summary}</p>
      <footer>
        <span>{sourceLabel(highlight.source)}</span>
        <span>{highlight.source.name || 'Nguồn đang cập nhật'}</span>
      </footer>
    </article>
  )
}

export function MarketHighlightsSection({
  areaID,
  areaName,
  year,
}: MarketHighlightsSectionProps) {
  const requestKey = year === null ? '' : `${areaID}:${year}`
  const [resultState, setResultState] = useState<{
    key: string
    result: MarketHighlightsResult
  } | null>(null)
  const [completedKey, setCompletedKey] = useState('')
  const [failure, setFailure] = useState<{
    key: string
    message: string
  } | null>(null)
  const result = resultState?.key === requestKey ? resultState.result : null
  const error = failure?.key === requestKey ? failure.message : null
  const loading = year !== null && completedKey !== requestKey

  useEffect(() => {
    if (year === null) return

    const controller = new AbortController()

    void getMarketAreaHighlights(areaID, year, controller.signal)
      .then((nextResult) => {
        setResultState({ key: requestKey, result: nextResult })
        setFailure(null)
      })
      .catch((requestError: unknown) => {
        if (isAbortError(requestError)) return
        setFailure({
          key: requestKey,
          message:
            requestError instanceof Error
              ? requestError.message
              : 'Không tải được điểm nổi bật của địa phương.',
        })
      })
      .finally(() => {
        if (!controller.signal.aborted) setCompletedKey(requestKey)
      })

    return () => controller.abort()
  }, [areaID, requestKey, year])

  if (year === null) return null

  return (
    <section
      className="market-highlights-section"
      aria-labelledby="market-highlights-title"
      aria-busy={loading}
    >
      <div className="market-highlights-heading">
        <div>
          <span className="eyebrow">Vị thế tương đối</span>
          <h2 id="market-highlights-title">Điểm nổi bật của {areaName}</h2>
          <p>
            So sánh năm {year} với các địa phương có dữ liệu trong cùng phiên
            bản địa giới.
          </p>
        </div>
        <span className="market-highlights-boundary">
          {result?.boundary_set.name ?? 'Đang xác định địa giới'}
        </span>
      </div>

      {error ? (
        <div className="market-highlights-message is-error" role="alert">
          {error}
        </div>
      ) : loading && result === null ? (
        <div className="market-highlights-message">Đang phân tích vị thế…</div>
      ) : result?.highlights.length ? (
        <div className={`market-highlights-grid ${loading ? 'is-refreshing' : ''}`}>
          {result.highlights.map((highlight) => (
            <HighlightCard
              key={highlight.indicator.code}
              highlight={highlight}
            />
          ))}
        </div>
      ) : (
        <div className="market-highlights-message">
          Chưa có chỉ tiêu nào thuộc nhóm cao hoặc thấp nổi bật trong năm {year}.
        </div>
      )}

      <p className="market-highlights-note">
        Điểm nổi bật chỉ dùng chỉ tiêu đã được cấu hình và có tối thiểu 5 địa
        phương để so sánh; không tự động thay thế đánh giá chuyên gia.
      </p>
    </section>
  )
}
