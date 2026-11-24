/**
 * Tạo và phân tích URL công khai cho tỉnh, xã/phường.
 *
 * Input: mã hành chính và tên tiếng Việt.
 * Output: route key dạng `24-bac-ninh` hoặc đường dẫn canonical đầy đủ.
 * Logic lõi: code đứng đầu URL là khóa tra cứu ổn định; slug chỉ để dễ đọc và
 * SEO. Code luôn giữ dạng string để không mất số 0 đầu của mã cấp xã.
 * Thư viện: JavaScript chuẩn, không phụ thuộc package slug bên ngoài.
 * Lưu ý: hàm slug loại dấu tiếng Việt, ký tự `đ` được xử lý riêng.
 */
import type { AreaSearchResult } from '../types/geography'

export function slugifyVietnamese(value: string): string {
  return value
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .replace(/đ/g, 'd')
    .replace(/Đ/g, 'D')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
}

export function areaRouteKey(code: string, name: string): string {
  return `${code}-${slugifyVietnamese(name)}`
}

export function codeFromRouteKey(routeKey?: string): string | null {
  if (!routeKey) {
    return null
  }

  const [code] = routeKey.split('-', 1)
  return /^\d+$/.test(code) ? code : null
}

export function provincePath(code: string, name: string): string {
  return `/dia-phuong/${areaRouteKey(code, name)}`
}

export function wardPath(
  provinceCode: string,
  provinceName: string,
  wardCode: string,
  wardName: string,
): string {
  return `${provincePath(provinceCode, provinceName)}/${areaRouteKey(wardCode, wardName)}`
}

export function searchResultPath(area: AreaSearchResult): string | null {
  if (area.admin_level === 1) {
    return provincePath(area.code, area.name)
  }

  if (area.admin_level === 3 && area.parent_code && area.parent_name) {
    return wardPath(
      area.parent_code,
      area.parent_name,
      area.code,
      area.name,
    )
  }

  return null
}
