/**
 * Bảng xếp hạng cấp tỉnh theo cùng chỉ tiêu, năm và bộ địa giới.
 * Hạng do API tính; tìm tên và phân trang không thay đổi hạng gốc.
 */
import { useEffect, useState } from 'react'
import { Link } from 'react-router'

import { getMarketRankings } from '../api/marketApi'
import type {
  IndicatorSource,
  MarketIndicatorSummary,
  MarketRankingResult,
} from '../types/market'
import { provincePath, slugifyVietnamese } from '../utils/geographyPath'
import { useTemporalLink } from '../utils/temporalSelection'
import { preferredMarketIndicatorCode } from '../utils/marketIndicatorSelection'
import './NationalMarketRankingSection.css'

interface NationalMarketRankingSectionProps {
  boundaryCode: string
  indicators: MarketIndicatorSummary[]
  years: number[]
}

type Order = MarketRankingResult['order']
type RankingRequestState =
  | { key: string; result: MarketRankingResult }
  | { key: string; error: string }

const API_PAGE_SIZE = 100
const VISIBLE_PAGE_SIZE = 10
const formatNumber = new Intl.NumberFormat('vi-VN', {
  maximumFractionDigits: 2,
})

const originLabels: Record<IndicatorSource['data_origin'], string> = {
  direct: 'Công bố trực tiếp',
  harmonized: 'Quy đổi địa giới',
  derived_metric: 'Chỉ tiêu tính toán',
  derived_score: 'Điểm tổng hợp',
}

async function loadRankings(
  indicatorCode: string,
  year: number,
  boundaryCode: string,
  order: Order,
  signal: AbortSignal,
): Promise<MarketRankingResult> {
  const first = await getMarketRankings(
    indicatorCode, year, boundaryCode, order, API_PAGE_SIZE, 0, signal,
  )
  const items = [...first.items]
  let current = first
  while (current.pagination.has_more && current.items.length > 0) {
    const offset = current.pagination.offset + current.items.length
    current = await getMarketRankings(
      indicatorCode, year, boundaryCode, order, API_PAGE_SIZE, offset, signal,
    )
    items.push(...current.items)
  }
  return { ...first, items }
}

export function NationalMarketRankingSection({
  boundaryCode,
  indicators,
  years,
}: NationalMarketRankingSectionProps) {
  const preferredCode = preferredMarketIndicatorCode(indicators)
  const temporalLink = useTemporalLink()
  const sortedYears = [...new Set(years)].sort((a, b) => b - a)
  const [indicatorCode, setIndicatorCode] = useState('')
  const [year, setYear] = useState(0)
  const [order, setOrder] = useState<Order>('desc')
  const [query, setQuery] = useState('')
  const [page, setPage] = useState(0)
  const [revision, setRevision] = useState(0)
  const [requestState, setRequestState] = useState<RankingRequestState | null>(null)

  const effectiveCode = indicators.some(({ code }) => code === indicatorCode)
    ? indicatorCode
    : preferredCode
  const effectiveYear = years.includes(year) ? year : sortedYears[0] ?? 0
  const canLoad = Boolean(boundaryCode && effectiveCode && effectiveYear)
  const requestKey = JSON.stringify([boundaryCode, effectiveCode, effectiveYear, order, revision])
  const currentState = requestState?.key === requestKey ? requestState : null
  const loading = canLoad && currentState === null
  const error = currentState && 'error' in currentState ? currentState.error : null
  const result = currentState && 'result' in currentState ? currentState.result : null
  const keyword = slugifyVietnamese(query.trim())
  const matches = result?.items.filter(({ area }) =>
    slugifyVietnamese(area.full_name).includes(keyword) || area.code === keyword,
  ) ?? []
  const pageCount = Math.ceil(matches.length / VISIBLE_PAGE_SIZE)
  const currentPage = Math.max(0, Math.min(page, pageCount - 1))
  const offset = currentPage * VISIBLE_PAGE_SIZE
  const rows = matches.slice(offset, offset + VISIBLE_PAGE_SIZE)

  useEffect(() => {
    if (!canLoad) return

    const controller = new AbortController()
    void loadRankings(effectiveCode, effectiveYear, boundaryCode, order, controller.signal)
      .then((value) => {
        if (!controller.signal.aborted) setRequestState({ key: requestKey, result: value })
      })
      .catch((reason: unknown) => {
        if (!controller.signal.aborted) {
          setRequestState({
            key: requestKey,
            error: reason instanceof Error ? reason.message : 'Không tải được bảng xếp hạng.',
          })
        }
      })

    return () => controller.abort()
  }, [boundaryCode, canLoad, effectiveCode, effectiveYear, order, requestKey])

  const refresh = () => {
    setPage(0)
    setRevision((value) => value + 1)
  }

  return (
    <section
      className="national-ranking"
      aria-labelledby="national-ranking-title"
      aria-busy={loading}
    >
      <header className="national-ranking__heading">
        <div>
          <span className="eyebrow">So sánh toàn quốc</span>
          <h2 id="national-ranking-title">Xếp hạng tỉnh, thành phố</h2>
          <p>So sánh cùng một chỉ tiêu, một năm và một bộ địa giới.</p>
        </div>
        {(result || boundaryCode) && (
          <span className="national-ranking__boundary">
            {result?.boundary_set.name ?? boundaryCode}
          </span>
        )}
      </header>

      {!canLoad ? (
        <p className="national-ranking__message" role="status">
          Chưa có chỉ tiêu và năm dữ liệu để xếp hạng trong bộ địa giới này.
        </p>
      ) : (
        <>
          <div className="national-ranking__filters">
            <label>
              <span>Chỉ tiêu</span>
              <select
                value={effectiveCode}
                onChange={(event) => {
                  setIndicatorCode(event.target.value)
                  refresh()
                }}
              >
                {indicators.map(({ code, name }) => (
                  <option key={code} value={code}>{name}</option>
                ))}
              </select>
            </label>
            <label>
              <span>Năm</span>
              <select
                value={effectiveYear}
                onChange={(event) => {
                  setYear(Number(event.target.value))
                  refresh()
                }}
              >
                {sortedYears.map((availableYear) => (
                  <option key={availableYear} value={availableYear}>{availableYear}</option>
                ))}
              </select>
            </label>
            <label>
              <span>Thứ tự</span>
              <select
                value={order}
                onChange={(event) => {
                  setOrder(event.target.value === 'asc' ? 'asc' : 'desc')
                  refresh()
                }}
              >
                <option value="desc">Cao đến thấp</option>
                <option value="asc">Thấp đến cao</option>
              </select>
            </label>
            <label>
              <span>Tìm tỉnh/thành trong bảng</span>
              <input
                type="search"
                placeholder="Ví dụ: Bắc Ninh"
                value={query}
                onChange={(event) => {
                  setQuery(event.target.value)
                  setPage(0)
                }}
              />
            </label>
          </div>

          {loading ? (
            <p className="national-ranking__message" role="status">Đang tải bảng xếp hạng…</p>
          ) : error ? (
            <div className="national-ranking__message national-ranking__message--error" role="alert">
              <span>{error}</span>
              <button type="button" onClick={refresh}>Thử lại</button>
            </div>
          ) : result ? (
            <>
              <p className="national-ranking__summary" aria-live="polite">
                <strong>{result.indicator.name} · {result.year}</strong>
                {' · '}
                {formatNumber.format(result.pagination.total)} tỉnh/thành có dữ liệu so sánh
              </p>

              {rows.length === 0 ? (
                <p className="national-ranking__message" role="status">
                  {result.items.length === 0
                    ? 'Không có dữ liệu so sánh cho chỉ tiêu và năm đã chọn.'
                    : 'Không tìm thấy tỉnh/thành phù hợp trong các địa phương có dữ liệu.'}
                </p>
              ) : (
                <div className="national-ranking__table">
                  <table aria-label="Kết quả xếp hạng địa phương">
                    <thead>
                      <tr>
                        <th scope="col">Hạng</th>
                        <th scope="col">Tỉnh/thành</th>
                        <th scope="col">Giá trị</th>
                        <th scope="col">Nguồn</th>
                      </tr>
                    </thead>
                    <tbody>
                      {rows.map((item) => (
                        <tr key={item.area.id}>
                          <td><span className="national-ranking__rank">{item.rank}</span></td>
                          <th scope="row">
                            <Link to={temporalLink(provincePath(item.area.code, item.area.name))}>
                              {item.area.full_name}
                            </Link>
                          </th>
                          <td className="national-ranking__value">
                            <strong>{formatNumber.format(item.value)}</strong>{' '}
                            {item.unit && <small>{item.unit}</small>}
                          </td>
                          <td>
                            {item.source.name || 'Chưa ghi rõ tên nguồn'}
                            <small>{originLabels[item.source.data_origin]}</small>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}

              {pageCount > 1 && (
                <nav className="national-ranking__pagination" aria-label="Trang kết quả xếp hạng">
                  <span aria-live="polite">
                    {offset + 1}–{offset + rows.length} / {matches.length} địa phương
                  </span>
                  <div>
                    <button
                      type="button"
                      disabled={currentPage === 0}
                      onClick={() => setPage(currentPage - 1)}
                    >
                      Trang trước
                    </button>
                    <button
                      type="button"
                      disabled={currentPage + 1 >= pageCount}
                      onClick={() => setPage(currentPage + 1)}
                    >
                      Trang sau
                    </button>
                  </div>
                </nav>
              )}
            </>
          ) : null}
        </>
      )}
    </section>
  )
}
