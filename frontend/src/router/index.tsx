/**
 * Khai báo toàn bộ route và loader dữ liệu của frontend.
 *
 * Input: URL trình duyệt và AbortSignal do React Router quản lý.
 * Output: route tree cho RouterProvider và dữ liệu loader cho từng page.
 * Luồng: parse mã hành chính từ route key -> gọi API -> kiểm tra canonical slug
 * -> render page hoặc redirect/404.
 * Logic lõi: backend luôn được tra cứu bằng code, không dùng slug hay database
 * ID; request bị hủy tự động khi navigation mới thay thế navigation cũ.
 * Thư viện: React Router Data Mode.
 */
import {
  createBrowserRouter,
  redirect,
  type LoaderFunctionArgs,
} from 'react-router'

import App from '../App'
import {
  getGeographySummary,
  getStoredBoundaryCode,
  getProvinceByCode,
  getProvinceWardBoundaries,
  getWardByProvinceAndCode,
  listProvinces,
  listProvinceWards,
} from '../api/geographyApi'
import {
  getAvailableMarketYears,
  getAreaIndicators,
  listAvailableMarketIndicators,
} from '../api/marketApi'
import { NotFoundPage } from '../pages/NotFoundPage'
import { ProvinceDirectoryPage } from '../pages/ProvinceDirectoryPage'
import { RouteErrorPage } from '../pages/RouteErrorPage'
import {
  areaRouteKey,
  codeFromRouteKey,
  provincePath,
  wardPath,
} from '../utils/geographyPath'

async function directoryLoader({ request }: LoaderFunctionArgs) {
  const [summary, provinces] = await Promise.all([
    getGeographySummary(request.signal),
    listProvinces(request.signal),
  ])

  return { summary, provinces }
}

async function homeLoader({ request }: LoaderFunctionArgs) {
  const [summary, provinces] = await Promise.all([
    getGeographySummary(request.signal),
    listProvinces(request.signal),
  ])

  const referenceProvince = provinces[0]
  if (!referenceProvince) {
    return {
      summary,
      provinces,
      marketYears: [],
      availableIndicators: [],
      boundaryCode: getStoredBoundaryCode(),
    }
  }

  const [yearsResult, indicatorsResult] = await Promise.allSettled([
    getAvailableMarketYears(referenceProvince.id, request.signal),
    listAvailableMarketIndicators(referenceProvince.id, '', request.signal),
  ])

  const availableYears =
    yearsResult.status === 'fulfilled' ? yearsResult.value : null
  const availableIndicators =
    indicatorsResult.status === 'fulfilled' ? indicatorsResult.value : null

  return {
    summary,
    provinces,
    marketYears: availableYears?.years ?? [],
    availableIndicators: availableIndicators?.indicators ?? [],
    boundaryCode:
      availableYears?.area.boundary_code ??
      availableIndicators?.area.boundary_code ??
      getStoredBoundaryCode(),
  }
}

async function provinceLoader({ params, request }: LoaderFunctionArgs) {
  const provinceCode = codeFromRouteKey(params.provinceKey)
  const requestURL = new URL(request.url)
  const requestedYear = Number(requestURL.searchParams.get('year'))

  if (!provinceCode) {
    throw new Response('Mã tỉnh/thành phố trong URL không hợp lệ.', {
      status: 404,
    })
  }

  const [province, wards, wardBoundaries] = await Promise.all([
    getProvinceByCode(provinceCode, request.signal),
    listProvinceWards(provinceCode, request.signal),
    getProvinceWardBoundaries(provinceCode, request.signal),
  ])

  const canonicalKey = areaRouteKey(province.code, province.name)
  if (params.provinceKey !== canonicalKey) {
    const canonicalURL = new URL(
      provincePath(province.code, province.name),
      requestURL.origin,
    )
    canonicalURL.search = requestURL.search
    return redirect(`${canonicalURL.pathname}${canonicalURL.search}`)
  }

  const [availableYears, availableIndicators] = await Promise.all([
    getAvailableMarketYears(province.id, request.signal),
    listAvailableMarketIndicators(province.id, '', request.signal),
  ])

  const marketYear = availableYears.years.includes(requestedYear)
    ? requestedYear
    : availableYears.years.at(-1)
  const indicatorOverview =
    marketYear === undefined
      ? null
      : await getAreaIndicators(province.id, marketYear, request.signal)

  return {
    province,
    wards,
    wardBoundaries,
    indicatorOverview,
    marketYears: availableYears.years,
    availableIndicators: availableIndicators.indicators,
  }
}

async function wardLoader({ params, request }: LoaderFunctionArgs) {
  const provinceCode = codeFromRouteKey(params.provinceKey)
  const wardCode = codeFromRouteKey(params.wardKey)

  if (!provinceCode || !wardCode) {
    throw new Response('Mã tỉnh hoặc mã xã/phường trong URL không hợp lệ.', {
      status: 404,
    })
  }

  const ward = await getWardByProvinceAndCode(
    provinceCode,
    wardCode,
    request.signal,
  )

  const parentCode = ward.parent_code ?? provinceCode
  const parentName = ward.parent_name ?? 'dia-phuong'
  const canonicalPath = wardPath(
    parentCode,
    parentName,
    ward.code,
    ward.name,
  )

  if (
    params.provinceKey !== areaRouteKey(parentCode, parentName) ||
    params.wardKey !== areaRouteKey(ward.code, ward.name)
  ) {
    return redirect(canonicalPath)
  }

  return { ward }
}

export const router = createBrowserRouter([
  {
    path: '/',
    Component: App,
    ErrorBoundary: RouteErrorPage,
    children: [
      {
        index: true,
        loader: homeLoader,
        lazy: async () => {
          const { HomePage } = await import('../pages/HomePage')
          return { Component: HomePage }
        },
      },
      {
        path: 'dia-phuong',
        loader: directoryLoader,
        Component: ProvinceDirectoryPage,
      },
      {
        path: 'dia-phuong/:provinceKey',
        loader: provinceLoader,
        lazy: async () => {
          const { ProvinceDetailPage } = await import(
            '../pages/ProvinceDetailPage'
          )
          return { Component: ProvinceDetailPage }
        },
      },
      {
        path: 'dia-phuong/:provinceKey/:wardKey',
        loader: wardLoader,
        lazy: async () => {
          const { WardDetailPage } = await import('../pages/WardDetailPage')
          return { Component: WardDetailPage }
        },
      },
      {
        path: '*',
        Component: NotFoundPage,
      },
    ],
  },
])
