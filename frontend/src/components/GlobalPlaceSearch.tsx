/**
 * Kết nối PlaceSearch hiện có với hệ thống route công khai.
 *
 * Input: kết quả search nhẹ từ backend thông qua callback của PlaceSearch.
 * Output: điều hướng tới trang tỉnh hoặc trang xã/phường tương ứng.
 * Logic lõi: chỉ điều hướng khi kết quả có đủ code và parent cho route canonical.
 * Thư viện: useNavigate của React Router.
 */
import { useNavigate } from 'react-router'

import { searchResultPath } from '../utils/geographyPath'
import { useTemporalLink } from '../utils/temporalSelection'
import { PlaceSearch } from './PlaceSearch'

export function GlobalPlaceSearch() {
  const navigate = useNavigate()
  const temporalLink = useTemporalLink()

  return (
    <PlaceSearch
      onSelect={(area) => {
        const path = searchResultPath(area)
        if (path) {
          void navigate(temporalLink(path))
        }
      }}
    />
  )
}
