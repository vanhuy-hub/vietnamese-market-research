/**
 * Bộ lọc nhiều điều kiện cho các địa phương trong cùng boundary set.
 * Form chỉ gọi API khi người dùng bấm lọc; pagination dùng lại bộ lọc đã gửi.
 */
import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react'
import { Link } from 'react-router'

import { screenMarketAreas } from '../api/marketApi'
import type {
  IndicatorSource,
  MarketIndicatorSummary,
  MarketScreeningRequest,
  MarketScreeningResult,
  ScreeningDirection,
  ScreeningOperator,
} from '../types/market'
import { provincePath } from '../utils/geographyPath'
import { useTemporalLink } from '../utils/temporalSelection'
import { preferredMarketIndicatorCode } from '../utils/marketIndicatorSelection'

const SCREENING_PAGE_SIZE = 10

const operatorOptions: Array<{ value: ScreeningOperator; label: string }> = [
  { value: 'gte', label: 'Lớn hơn hoặc bằng' },
  { value: 'lte', label: 'Nhỏ hơn hoặc bằng' },
  { value: 'gt', label: 'Lớn hơn' },
  { value: 'lt', label: 'Nhỏ hơn' },
  { value: 'eq', label: 'Bằng' },
]

interface EditableCriterion {
  id: number
  indicatorCode: string
  operator: ScreeningOperator
  value: string
}

interface MarketScreeningSectionProps {
  boundaryCode: string
  indicators: MarketIndicatorSummary[]
  years: number[]
}

type ScreeningRequestBase = Omit<MarketScreeningRequest, 'offset'>

const valueFormatter = new Intl.NumberFormat('vi-VN', {
  maximumFractionDigits: 2,
})

function isAbortError(error: unknown): boolean {
  return error instanceof DOMException && error.name === 'AbortError'
}

function originLabel(origin: IndicatorSource['data_origin']): string {
  switch (origin) {
    case 'harmonized': return 'Quy đổi địa giới'
    case 'derived_metric': return 'Chỉ tiêu hệ thống tính'
    case 'derived_score': return 'Điểm hỗ trợ quyết định'
    default: return 'Nguồn trực tiếp'
  }
}

export function MarketScreeningSection({
  boundaryCode,
  indicators,
  years,
}: MarketScreeningSectionProps) {
  const temporalLink = useTemporalLink()
  const firstIndicatorCode = preferredMarketIndicatorCode(indicators)
  const [year, setYear] = useState(years.at(-1) ?? 0)
  const [criteria, setCriteria] = useState<EditableCriterion[]>([
    {
      id: 1,
      indicatorCode: firstIndicatorCode,
      operator: 'gte',
      value: '',
    },
  ])
  const [sortIndicatorCode, setSortIndicatorCode] = useState(firstIndicatorCode)
  const [sortDirection, setSortDirection] =
    useState<ScreeningDirection>('desc')
  const [activeRequest, setActiveRequest] =
    useState<ScreeningRequestBase | null>(null)
  const [result, setResult] = useState<MarketScreeningResult | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const nextCriterionID = useRef(2)
  const requestController = useRef<AbortController | null>(null)

  const indicatorByCode = useMemo(
    () => new Map(indicators.map((indicator) => [indicator.code, indicator])),
    [indicators],
  )
  const selectedCodes = useMemo(
    () => new Set(criteria.map((criterion) => criterion.indicatorCode)),
    [criteria],
  )
  const canAddCriterion =
    criteria.length < Math.min(10, indicators.length)

  useEffect(
    () => () => {
      requestController.current?.abort()
    },
    [],
  )

  function updateCriterion(
    id: number,
    patch: Partial<Omit<EditableCriterion, 'id'>>,
  ) {
    setCriteria((current) =>
      current.map((criterion) =>
        criterion.id === id ? { ...criterion, ...patch } : criterion,
      ),
    )
  }

  function addCriterion() {
    const availableIndicator = indicators.find(
      (indicator) => !selectedCodes.has(indicator.code),
    )
    if (!availableIndicator) return

    const id = nextCriterionID.current
    nextCriterionID.current += 1
    setCriteria((current) => [
      ...current,
      {
        id,
        indicatorCode: availableIndicator.code,
        operator: 'gte',
        value: '',
      },
    ])
  }

  function removeCriterion(id: number) {
    setCriteria((current) => current.filter((criterion) => criterion.id !== id))
  }

  async function loadScreening(
    requestBase: ScreeningRequestBase,
    offset: number,
  ) {
    requestController.current?.abort()
    const controller = new AbortController()
    requestController.current = controller
    setLoading(true)
    setError(null)

    try {
      const nextResult = await screenMarketAreas(
        { ...requestBase, offset },
        controller.signal,
      )
      setResult(nextResult)
    } catch (requestError: unknown) {
      if (isAbortError(requestError)) return
      setError(
        requestError instanceof Error
          ? requestError.message
          : 'Không thể sàng lọc địa phương.',
      )
    } finally {
      if (!controller.signal.aborted) setLoading(false)
    }
  }

  function submitScreening(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()

    const codes = criteria.map((criterion) => criterion.indicatorCode)
    if (new Set(codes).size !== codes.length) {
      setError('Mỗi chỉ tiêu chỉ được dùng một lần trong bộ điều kiện.')
      return
    }

    const parsedCriteria = criteria.map((criterion) => ({
      indicator_code: criterion.indicatorCode,
      operator: criterion.operator,
      value: Number(criterion.value),
    }))
    if (
      parsedCriteria.some(
        (criterion, index) =>
          criteria[index]?.value.trim() === '' || !Number.isFinite(criterion.value),
      )
    ) {
      setError('Hãy nhập một ngưỡng số hợp lệ cho mọi điều kiện.')
      return
    }

    const requestBase: ScreeningRequestBase = {
      boundary_code: boundaryCode,
      year,
      criteria: parsedCriteria,
      sort: {
        indicator_code: sortIndicatorCode,
        direction: sortDirection,
      },
      limit: SCREENING_PAGE_SIZE,
    }

    setActiveRequest(requestBase)
    void loadScreening(requestBase, 0)
  }

  if (indicators.length === 0 || years.length === 0) {
    return (
      <section className="market-screening-section" aria-labelledby="market-screening-title">
        <div className="market-screening-empty">
          <h2 id="market-screening-title">Sàng lọc địa bàn</h2>
          <p>Cần ít nhất một chỉ tiêu và một năm có dữ liệu để tạo bộ lọc.</p>
        </div>
      </section>
    )
  }

  return (
    <section
      className="market-screening-section"
      aria-labelledby="market-screening-title"
    >
      <div className="market-screening-heading">
        <div>
          <span className="eyebrow">Tìm kiếm thị trường</span>
          <h2 id="market-screening-title">Sàng lọc địa bàn theo điều kiện</h2>
          <p>
            Kết hợp nhiều chỉ tiêu để tìm các tỉnh, thành phù hợp trong cùng
            phiên bản địa giới.
          </p>
        </div>
        <span>{result?.boundary_set.name ?? boundaryCode}</span>
      </div>

      <form className="market-screening-form" onSubmit={submitScreening}>
        <div className="market-screening-form-topline">
          <label>
            <span>Năm dữ liệu</span>
            <select value={year} onChange={(event) => setYear(Number(event.target.value))}>
              {[...years].reverse().map((availableYear) => (
                <option key={availableYear} value={availableYear}>
                  {availableYear}
                </option>
              ))}
            </select>
          </label>

          <div className="market-screening-form-hint">
            Tất cả điều kiện bên dưới phải đồng thời thỏa mãn.
          </div>
        </div>

        <div className="market-screening-criteria">
          {criteria.map((criterion, index) => (
            <div className="market-screening-criterion" key={criterion.id}>
              <span className="market-screening-criterion-index">
                Điều kiện {index + 1}
              </span>

              <label>
                <span>Chỉ tiêu</span>
                <select
                  value={criterion.indicatorCode}
                  onChange={(event) =>
                    updateCriterion(criterion.id, {
                      indicatorCode: event.target.value,
                    })
                  }
                >
                  {indicators.map((indicator) => (
                    <option
                      key={indicator.code}
                      value={indicator.code}
                      disabled={
                        indicator.code !== criterion.indicatorCode &&
                        selectedCodes.has(indicator.code)
                      }
                    >
                      {indicator.name}
                    </option>
                  ))}
                </select>
              </label>

              <label>
                <span>Phép so sánh</span>
                <select
                  value={criterion.operator}
                  onChange={(event) =>
                    updateCriterion(criterion.id, {
                      operator: event.target.value as ScreeningOperator,
                    })
                  }
                >
                  {operatorOptions.map((operator) => (
                    <option key={operator.value} value={operator.value}>
                      {operator.label}
                    </option>
                  ))}
                </select>
              </label>

              <label>
                <span>Ngưỡng giá trị</span>
                <input
                  type="number"
                  step="any"
                  required
                  value={criterion.value}
                  onChange={(event) =>
                    updateCriterion(criterion.id, { value: event.target.value })
                  }
                  placeholder={
                    indicatorByCode.get(criterion.indicatorCode)?.default_unit ??
                    'Nhập giá trị'
                  }
                />
              </label>

              <button
                className="market-screening-remove"
                type="button"
                disabled={criteria.length === 1}
                onClick={() => removeCriterion(criterion.id)}
                aria-label={`Xóa điều kiện ${index + 1}`}
              >
                Xóa
              </button>
            </div>
          ))}
        </div>

        <button
          className="market-screening-add"
          type="button"
          disabled={!canAddCriterion}
          onClick={addCriterion}
        >
          Thêm điều kiện
        </button>

        <div className="market-screening-sort">
          <strong>Sắp xếp kết quả</strong>
          <label>
            <span>Theo chỉ tiêu</span>
            <select
              value={sortIndicatorCode}
              onChange={(event) => setSortIndicatorCode(event.target.value)}
            >
              {indicators.map((indicator) => (
                <option key={indicator.code} value={indicator.code}>
                  {indicator.name}
                </option>
              ))}
            </select>
          </label>
          <label>
            <span>Thứ tự</span>
            <select
              value={sortDirection}
              onChange={(event) =>
                setSortDirection(event.target.value as ScreeningDirection)
              }
            >
              <option value="desc">Cao nhất trước</option>
              <option value="asc">Thấp nhất trước</option>
            </select>
          </label>
          <button type="submit" disabled={loading}>
            {loading ? 'Đang sàng lọc…' : 'Lọc địa phương'}
          </button>
        </div>
      </form>

      {error && (
        <div className="market-screening-error" role="alert">
          {error}
        </div>
      )}

      {result && (
        <div className={`market-screening-results ${loading ? 'is-loading' : ''}`}>
          <div className="market-screening-results-heading">
            <div>
              <span>Kết quả năm {result.year}</span>
              <strong>{result.pagination.total} địa phương phù hợp</strong>
            </div>
            <span>
              Sắp theo {result.sort.indicator.name.toLocaleLowerCase('vi-VN')}
            </span>
          </div>

          {result.items.length === 0 ? (
            <div className="market-screening-empty">
              <h3>Không tìm thấy địa phương phù hợp</h3>
              <p>Hãy nới lỏng ngưỡng hoặc chọn một năm dữ liệu khác.</p>
            </div>
          ) : (
            <div className="market-screening-table-scroll">
              <table className="market-screening-table">
                <thead>
                  <tr>
                    <th>Địa phương</th>
                    {result.criteria.map((criterion) => (
                      <th key={criterion.indicator.code}>
                        {criterion.indicator.name}
                      </th>
                    ))}
                    <th>{result.sort.indicator.name} · sắp xếp</th>
                  </tr>
                </thead>
                <tbody>
                  {result.items.map((item) => (
                    <tr key={item.area.id}>
                      <th scope="row">
                        <Link to={temporalLink(provincePath(item.area.code, item.area.name))}>
                          {item.area.full_name}
                        </Link>
                        <small>Mã {item.area.code}</small>
                      </th>
                      {item.values.map((value) => (
                        <td key={value.indicator.code}>
                          <strong>{valueFormatter.format(value.value)}</strong>
                          <small>{value.unit}</small>
                        </td>
                      ))}
                      <td>
                        <strong>{valueFormatter.format(item.sort_value)}</strong>
                        <small>{item.sort_unit}</small>
                        <em>{originLabel(item.sort_source.data_origin)}</em>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}

          {result.pagination.total > 0 && activeRequest && (
            <div className="market-screening-pagination">
              <button
                type="button"
                disabled={result.pagination.offset === 0 || loading}
                onClick={() =>
                  void loadScreening(
                    activeRequest,
                    Math.max(0, result.pagination.offset - SCREENING_PAGE_SIZE),
                  )
                }
              >
                Trang trước
              </button>
              <span>
                {result.pagination.offset + 1}–
                {Math.min(
                  result.pagination.offset + result.pagination.limit,
                  result.pagination.total,
                )}{' '}
                trên {result.pagination.total}
              </span>
              <button
                type="button"
                disabled={!result.pagination.has_more || loading}
                onClick={() =>
                  void loadScreening(
                    activeRequest,
                    result.pagination.offset + SCREENING_PAGE_SIZE,
                  )
                }
              >
                Trang sau
              </button>
            </div>
          )}
        </div>
      )}
    </section>
  )
}
