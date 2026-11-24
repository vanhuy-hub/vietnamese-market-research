/**
 * Bộ chọn phiên bản địa giới cho từng trình duyệt.
 *
 * Input: danh sách boundary set từ GET /api/v1/boundary-sets.
 * Output: boundary_code được lưu trong localStorage và gắn vào mọi geography API.
 * Luồng: tải danh sách -> chọn mặc định active hoặc lựa chọn đã lưu -> khi đổi
 * thì revalidate toàn bộ React Router loader đang hiển thị.
 * Logic lõi: không cập nhật is_active trong database, nên nhiều người dùng có
 * thể xem hai phiên bản địa giới đồng thời mà không tranh chấp trạng thái.
 * Thư viện: React và React Router; không có dependency bên thứ ba mới.
 */
import { useEffect, useState } from 'react'
import { useRevalidator } from 'react-router'

import {
  BOUNDARY_CHANGE_EVENT,
  getStoredBoundaryCode,
  listBoundarySets,
  setStoredBoundaryCode,
} from '../api/geographyApi'
import type { BoundarySet } from '../types/geography'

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
  const revalidator = useRevalidator()
  const [boundarySets, setBoundarySets] = useState<BoundarySet[]>([])
  const [selectedCode, setSelectedCode] = useState(
    getStoredBoundaryCode,
  )
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    const controller = new AbortController()

    void listBoundarySets(controller.signal)
      .then((items) => {
        if (controller.signal.aborted) {
          return
        }

        setBoundarySets(items)

        const storedCode = getStoredBoundaryCode()
        const storedIsValid = items.some(
          (item) => item.code === storedCode,
        )
        const fallback = items.find((item) => item.is_active) ?? items[0]
        const nextCode = storedIsValid ? storedCode : fallback?.code ?? ''

        if (nextCode !== storedCode) {
          setStoredBoundaryCode(nextCode)
        }

        setSelectedCode(nextCode)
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

  function handleChange(nextCode: string) {
    if (!nextCode || nextCode === selectedCode) {
      return
    }

    setSelectedCode(nextCode)
    setStoredBoundaryCode(nextCode)
    window.dispatchEvent(new Event(BOUNDARY_CHANGE_EVENT))
    revalidator.revalidate()
  }

  return (
    <label className="boundary-selector">
      <span>Phiên bản địa giới</span>
      <select
        value={selectedCode}
        disabled={boundarySets.length === 0 || revalidator.state !== 'idle'}
        onChange={(event) => handleChange(event.target.value)}
        aria-label="Chọn phiên bản địa giới hành chính"
      >
        {boundarySets.length === 0 && (
          <option value="">Đang tải…</option>
        )}
        {boundarySets.map((boundarySet) => (
          <option key={boundarySet.id} value={boundarySet.code}>
            {boundaryLabel(boundarySet)}
          </option>
        ))}
      </select>
      {error && <small role="alert">{error}</small>}
    </label>
  )
}
