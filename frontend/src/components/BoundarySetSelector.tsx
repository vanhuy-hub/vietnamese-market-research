/**
 * Bộ chọn phiên bản địa giới cho từng trình duyệt.
 *
 * Input: danh sách boundary set từ GET /api/v1/boundary-sets.
 * Output: tham số boundary trong URL và lựa chọn mặc định đã lưu.
 * Luồng: URL được ưu tiên; nếu không có URL, dùng lựa chọn đã lưu hoặc bộ đang áp dụng.
 * Logic lõi: không cập nhật is_active trong database, nên nhiều người dùng có
 * thể xem hai phiên bản địa giới đồng thời mà không tranh chấp trạng thái.
 * Thư viện: React và React Router; không có dependency bên thứ ba mới.
 */
import { useEffect, useState } from 'react'
import { useNavigation, useSearchParams } from 'react-router'

import {
  BOUNDARY_CHANGE_EVENT,
  getBoundaryCoverage,
  getStoredBoundaryCode,
  listBoundarySets,
  setStoredBoundaryCode,
} from '../api/geographyApi'
import type { BoundaryCoverage, BoundarySet } from '../types/geography'
import { BOUNDARY_PARAM, localizedDate } from '../utils/temporalSelection'

function boundaryLabel(boundarySet: BoundarySet): string {
  if (boundarySet.code === 'vn_admin_pre_2025_63') {
    return `Trước sáp nhập (${boundarySet.province_count} tỉnh/thành)`
  }

  if (boundarySet.code === 'vn_admin_2025_34') {
    return `Sau sáp nhập (${boundarySet.province_count} tỉnh/thành)`
  }

  return `${boundarySet.name} (${boundarySet.province_count} tỉnh/thành)`
}

export function BoundarySetSelector() {
  const navigation = useNavigation()
  const [searchParams, setSearchParams] = useSearchParams()
  const [boundarySets, setBoundarySets] = useState<BoundarySet[]>([])
  const [fallbackCode, setFallbackCode] = useState(getStoredBoundaryCode)
  const urlBoundary = searchParams.get(BOUNDARY_PARAM)?.trim()
  const selectedCode = urlBoundary || fallbackCode
  const selected = boundarySets.find(({ code }) => code === selectedCode)
  const validDates = [selected?.effective_from && 'từ ' + localizedDate(selected.effective_from),
    selected?.effective_to && 'đến ' + localizedDate(selected.effective_to)].filter(Boolean).join(' · ')
  const [error, setError] = useState<string | null>(null)
  const [coverage, setCoverage] = useState<BoundaryCoverage | null>(null)
  const wardCoverage = coverage?.boundary_code === selected?.code ? coverage : null

  useEffect(() => {
    const controller = new AbortController()

    void listBoundarySets(controller.signal)
      .then((items) => {
        if (controller.signal.aborted) {
          return
        }

        setBoundarySets(items)

        const storedCode = getStoredBoundaryCode()
        const fallback = items.find((item) => item.is_active) ?? items[0]
        const nextCode = storedCode || fallback?.code || ''

        setFallbackCode(nextCode)
      })
      .catch((loadError: unknown) => {
        if (
          loadError instanceof DOMException &&
          loadError.name === 'AbortError'
        ) {
          return
        }

        setError('Không tải được phiên bản địa giới.')
      })

    return () => controller.abort()
  }, [])

  useEffect(() => {
    const code = selected?.code
    if (!code) return

    const controller = new AbortController()
    void getBoundaryCoverage(code, 3, controller.signal)
      .then((next) => {
        if (!controller.signal.aborted) setCoverage(next)
      })
      .catch(() => {
        if (!controller.signal.aborted) setCoverage(null)
      })

    return () => controller.abort()
  }, [selected?.code])

  function handleChange(nextCode: string) {
    if (!nextCode || nextCode === selectedCode) {
      return
    }

    setFallbackCode(nextCode)
    setStoredBoundaryCode(nextCode)
    const nextParams = new URLSearchParams(searchParams)
    nextParams.set(BOUNDARY_PARAM, nextCode)
    setSearchParams(nextParams)
  }

  useEffect(() => {
    window.dispatchEvent(new Event(BOUNDARY_CHANGE_EVENT))
  }, [selectedCode])

  return (
    <label className="boundary-selector">
      <span>Phiên bản địa giới</span>
      <select
        value={selectedCode}
        disabled={boundarySets.length === 0 || navigation.state !== 'idle'}
        onChange={(event) => handleChange(event.target.value)}
        aria-label="Chọn phiên bản địa giới hành chính"
      >
        {boundarySets.length === 0 && (
          <option value={selectedCode}>Đang tải…</option>
        )}
        {boundarySets.length > 0 && selectedCode && !selected && (
          <option value={selectedCode}>Không có địa giới {selectedCode}</option>
        )}
        {boundarySets.map((boundarySet) => (
          <option key={boundarySet.id} value={boundarySet.code}>
            {boundaryLabel(boundarySet)}
          </option>
        ))}
      </select>
      {selected && (
        <small>Hiệu lực địa giới: {validDates || 'chưa ghi mốc ngày'}</small>
      )}
      {wardCoverage && wardCoverage.polygon_count < wardCoverage.area_count && (
        <small>
          Có ranh giới: {wardCoverage.polygon_count.toLocaleString('vi-VN')}/
          {wardCoverage.area_count.toLocaleString('vi-VN')} đơn vị cấp xã
        </small>
      )}
      {error && <small role="alert">{error}</small>}
    </label>
  )
}
