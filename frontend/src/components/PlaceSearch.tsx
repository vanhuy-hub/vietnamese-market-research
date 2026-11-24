/**
 * Ô tìm kiếm địa phương có debounce và phân trang theo offset.
 *
 * Luồng:
 * 1. Người dùng gõ; chờ 1 giây không đổi mới gọi API.
 * 2. Query mới hủy request và kết quả của query cũ.
 * 3. Cuộn gần cuối danh sách sẽ lấy trang tiếp theo bằng offset hiện tại.
 * 4. Chọn kết quả chỉ gửi item nhẹ lên App; App tải detail theo id.
 */
import { useEffect, useRef, useState } from 'react'
import type { UIEvent } from 'react'

import {
  BOUNDARY_CHANGE_EVENT,
  searchAdminAreas,
} from '../api/geographyApi'
import type { AreaSearchResult } from '../types/geography'

const SEARCH_DEBOUNCE_MS = 1000
const SEARCH_PAGE_SIZE = 10
const LOAD_MORE_THRESHOLD_PX = 48

interface PlaceSearchProps {
  onSelect: (area: AreaSearchResult) => void
}

function adminTypeLabel(adminType: string): string {
  switch (adminType) {
    case 'province':
      return 'Tỉnh'
    case 'municipality':
      return 'Thành phố'
    case 'ward':
      return 'Phường'
    case 'commune':
      return 'Xã'
    case 'township':
      return 'Thị trấn'
    case 'special_zone':
      return 'Đặc khu'
    default:
      return adminType
  }
}

function mergeUniqueResults(
  current: AreaSearchResult[],
  incoming: AreaSearchResult[],
): AreaSearchResult[] {
  const byID = new Map(current.map((area) => [area.id, area]))

  for (const area of incoming) {
    byID.set(area.id, area)
  }

  return Array.from(byID.values())
}

export function PlaceSearch({ onSelect }: PlaceSearchProps) {
  const [query, setQuery] = useState('')
  const [results, setResults] = useState<AreaSearchResult[]>([])
  const [loading, setLoading] = useState(false)
  const [loadingMore, setLoadingMore] = useState(false)
  const [hasSearched, setHasSearched] = useState(false)
  const [hasMore, setHasMore] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const searchRequestRef = useRef<AbortController | null>(null)
  const loadMoreRequestRef = useRef<AbortController | null>(null)
  const activeQueryRef = useRef('')
  const skipNextSearchRef = useRef(false)

  useEffect(() => {
    const normalizedQuery = query.trim()

    searchRequestRef.current?.abort()
    loadMoreRequestRef.current?.abort()
    loadMoreRequestRef.current = null
    activeQueryRef.current = normalizedQuery

    if (skipNextSearchRef.current) {
      skipNextSearchRef.current = false
      return
    }

    if (normalizedQuery.length < 2) {
      return
    }

    const debounceTimer = window.setTimeout(() => {
      const controller = new AbortController()
      searchRequestRef.current = controller

      setLoading(true)
      setHasSearched(true)

      void searchAdminAreas(
        normalizedQuery,
        0,
        SEARCH_PAGE_SIZE,
        controller.signal,
      )
        .then((items) => {
          if (
            !controller.signal.aborted &&
            activeQueryRef.current === normalizedQuery
          ) {
            setResults(items)
            setHasMore(items.length === SEARCH_PAGE_SIZE)
          }
        })
        .catch((searchError: unknown) => {
          if (
            searchError instanceof DOMException &&
            searchError.name === 'AbortError'
          ) {
            return
          }

          if (activeQueryRef.current === normalizedQuery) {
            setError(
              searchError instanceof Error
                ? searchError.message
                : 'Không tìm kiếm được địa phương.',
            )
          }
        })
        .finally(() => {
          if (
            searchRequestRef.current === controller &&
            activeQueryRef.current === normalizedQuery
          ) {
            setLoading(false)
          }
        })
    }, SEARCH_DEBOUNCE_MS)

    return () => {
      window.clearTimeout(debounceTimer)
      searchRequestRef.current?.abort()
    }
  }, [query])

  useEffect(() => {
    return () => {
      searchRequestRef.current?.abort()
      loadMoreRequestRef.current?.abort()
    }
  }, [])

  useEffect(() => {
    function resetSearchForBoundaryChange() {
      searchRequestRef.current?.abort()
      loadMoreRequestRef.current?.abort()
      searchRequestRef.current = null
      loadMoreRequestRef.current = null
      activeQueryRef.current = ''
      setQuery('')
      setResults([])
      setLoading(false)
      setLoadingMore(false)
      setHasSearched(false)
      setHasMore(false)
      setError(null)
    }

    window.addEventListener(
      BOUNDARY_CHANGE_EVENT,
      resetSearchForBoundaryChange,
    )

    return () => {
      window.removeEventListener(
        BOUNDARY_CHANGE_EVENT,
        resetSearchForBoundaryChange,
      )
    }
  }, [])

  async function loadNextPage() {
    const normalizedQuery = activeQueryRef.current

    if (
      normalizedQuery.length < 2 ||
      loading ||
      loadingMore ||
      loadMoreRequestRef.current !== null ||
      !hasMore
    ) {
      return
    }

    const controller = new AbortController()
    loadMoreRequestRef.current = controller

    const nextOffset = results.length
    setLoadingMore(true)

    try {
      const items = await searchAdminAreas(
        normalizedQuery,
        nextOffset,
        SEARCH_PAGE_SIZE,
        controller.signal,
      )

      if (
        controller.signal.aborted ||
        activeQueryRef.current !== normalizedQuery
      ) {
        return
      }

      const merged = mergeUniqueResults(results, items)
      setResults(merged)

      // Nếu backend chưa áp dụng offset và trả lại cùng trang, dừng tải thêm
      // để tránh vòng lặp request vô hạn.
      setHasMore(
        items.length === SEARCH_PAGE_SIZE &&
          merged.length > results.length,
      )
    } catch (loadError) {
      if (
        loadError instanceof DOMException &&
        loadError.name === 'AbortError'
      ) {
        return
      }

      setError(
        loadError instanceof Error
          ? loadError.message
          : 'Không tải thêm được địa phương.',
      )
    } finally {
      if (loadMoreRequestRef.current === controller) {
        loadMoreRequestRef.current = null
        setLoadingMore(false)
      }
    }
  }

  function handleQueryChange(nextQuery: string) {
    searchRequestRef.current?.abort()
    loadMoreRequestRef.current?.abort()
    loadMoreRequestRef.current = null
    activeQueryRef.current = nextQuery.trim()

    setQuery(nextQuery)
    setResults([])
    setHasMore(false)
    setError(null)
    setLoading(false)
    setLoadingMore(false)
    setHasSearched(false)
  }

  function handleResultsScroll(event: UIEvent<HTMLUListElement>) {
    const list = event.currentTarget
    const remaining = list.scrollHeight - list.scrollTop - list.clientHeight

    if (remaining <= LOAD_MORE_THRESHOLD_PX) {
      void loadNextPage()
    }
  }

  function handleResultSelect(area: AreaSearchResult) {
    searchRequestRef.current?.abort()
    loadMoreRequestRef.current?.abort()
    loadMoreRequestRef.current = null
    skipNextSearchRef.current = true
    activeQueryRef.current = area.full_name.trim()
    setQuery(area.full_name)
    setResults([])
    setHasSearched(false)
    setHasMore(false)
    onSelect(area)
  }

  return (
    <section className="place-search" aria-label="Tìm kiếm địa phương">
      <div className="place-search-form" role="search">
        <label htmlFor="place-search-input">Tìm tỉnh, xã hoặc phường</label>

        <div className="place-search-control">
          <input
            id="place-search-input"
            type="search"
            value={query}
            onChange={(event) => handleQueryChange(event.target.value)}
            placeholder="Nhập ít nhất 2 ký tự, ví dụ: Hà Nội"
            autoComplete="off"
            aria-describedby="place-search-status"
          />
        </div>
      </div>

      <div
        id="place-search-status"
        className="place-search-status"
        aria-live="polite"
      >
        {loading && 'Đang tìm kiếm…'}
        {!loading && query.trim().length === 1 &&
          'Nhập thêm 1 ký tự để tìm kiếm.'}
      </div>

      {error && (
        <p className="place-search-error" role="alert">
          {error}
        </p>
      )}

      {results.length > 0 && (
        <ul className="place-search-results" onScroll={handleResultsScroll}>
          {results.map((area) => (
            <li key={area.id}>
              <button type="button" onClick={() => handleResultSelect(area)}>
                <span className="place-search-result-name">
                  <strong>{area.full_name}</strong>
                  {area.parent_name && <small>{area.parent_name}</small>}
                </span>

                <span className="place-search-type">
                  {adminTypeLabel(area.admin_type)}
                </span>
              </button>
            </li>
          ))}

          {loadingMore && (
            <li className="place-search-loading-more">Đang tải thêm…</li>
          )}

          {!hasMore && results.length >= SEARCH_PAGE_SIZE && (
            <li className="place-search-loading-more">
              Đã hiển thị hết kết quả.
            </li>
          )}
        </ul>
      )}

      {hasSearched && !loading && !error && results.length === 0 && (
        <p className="place-search-empty">Không tìm thấy địa phương phù hợp.</p>
      )}
    </section>
  )
}
