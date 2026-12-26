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
  GeographyRequestError,
  getGeographySummary,
  getBoundaryCodeForSearch,
  getProvinceByCode,
  getProvinceWardBoundaries,
  getWardByProvinceAndCode,
  listBoundarySets,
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
  const boundaryCode = getBoundaryCodeForSearch(new URL(request.url).search)
  const [summary, provinces] = await Promise.all([
    getGeographySummary(request.signal, boundaryCode),
    listProvinces(request.signal, boundaryCode),
  ])

  return { summary, provinces }
}

async function homeLoader({ request }: LoaderFunctionArgs) {
  const boundaryCode = getBoundaryCodeForSearch(new URL(request.url).search)
  const [summary, provinces, boundarySets] = await Promise.all([
    getGeographySummary(request.signal, boundaryCode),
    listProvinces(request.signal, boundaryCode),
    listBoundarySets(request.signal).catch(() => []),
  ])
  const effectiveBoundaryCode = boundaryCode || boundarySets.find(({ is_active }) => is_active)?.code || ''

  const referenceProvince = provinces[0]
  if (!referenceProvince) {
    return {
      summary,
      provinces,
      marketYears: [],
      availableIndicators: [],
      boundaryCode: effectiveBoundaryCode,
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
      effectiveBoundaryCode,
  }
}

async function provinceLoader({ params, request }: LoaderFunctionArgs) {
  const provinceCode = codeFromRouteKey(params.provinceKey)
  const requestURL = new URL(request.url)
  const requestedYear = Number(requestURL.searchParams.get('year'))
  const boundaryCode = getBoundaryCodeForSearch(requestURL.search)

  if (!provinceCode) {
    throw new Response('Mã tỉnh/thành phố trong URL không hợp lệ.', {
      status: 404,
    })
  }

  const [province, wards, wardBoundaries] = await Promise.all([
    getProvinceByCode(provinceCode, request.signal, boundaryCode),
    listProvinceWards(provinceCode, request.signal, boundaryCode),
    getProvinceWardBoundaries(provinceCode, request.signal, boundaryCode),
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
  const requestURL = new URL(request.url)
  const boundaryCode = getBoundaryCodeForSearch(requestURL.search)

  if (!provinceCode || !wardCode) {
    throw new Response('Mã tỉnh hoặc mã xã/phường trong URL không hợp lệ.', {
      status: 404,
    })
  }

  const ward = await getWardByProvinceAndCode(
    provinceCode,
    wardCode,
    request.signal,
    boundaryCode,
  ).catch((error: unknown) => {
    if (error instanceof GeographyRequestError && error.status === 404) {
      throw new Response(
        'Không tìm thấy xã/phường này trong bộ địa giới đã chọn. Hãy tìm theo tên hoặc mã trong danh bạ của bộ đó.',
        { status: 404 },
      )
    }
    throw error
  })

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
    return redirect(canonicalPath + requestURL.search)
  }

  const requestedYear = Number(requestURL.searchParams.get('year'))
  try {
    const [availableYears, availableIndicators] = await Promise.all([
      getAvailableMarketYears(ward.id, request.signal),
      listAvailableMarketIndicators(ward.id, '', request.signal),
    ])
    const year = availableYears.years.includes(requestedYear) ? requestedYear : availableYears.years.at(-1)
    const indicatorOverview = year === undefined ? null : await getAreaIndicators(ward.id, year, request.signal)
    return { ward, indicatorOverview, marketYears: availableYears.years, availableIndicators: availableIndicators.indicators, marketError: false }
  } catch (error) {
    if (request.signal.aborted) throw error
    return { ward, indicatorOverview: null, marketYears: [], availableIndicators: [], marketError: true }
  }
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
        ErrorBoundary: RouteErrorPage,
        lazy: async () => {
          const { HomePage } = await import('../pages/HomePage')
          return { Component: HomePage }
        },
      },
      {
        path: 'dia-phuong',
        loader: directoryLoader,
        ErrorBoundary: RouteErrorPage,
        Component: ProvinceDirectoryPage,
      },
      {
        path: 'dia-phuong/:provinceKey',
        loader: provinceLoader,
        shouldRevalidate: ({ currentUrl, nextUrl, formMethod, defaultShouldRevalidate }) => {
          if (!formMethod && currentUrl.pathname === nextUrl.pathname && currentUrl.search !== nextUrl.search) {
            const prev = new URLSearchParams(currentUrl.search)
            const next = new URLSearchParams(nextUrl.search)
            const tabChanged = prev.get('tab') !== next.get('tab')
            prev.delete('tab')
            next.delete('tab')
            if (tabChanged && prev.toString() === next.toString()) return false
          }
          return defaultShouldRevalidate
        },
        ErrorBoundary: RouteErrorPage,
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
        shouldRevalidate: ({ currentUrl, nextUrl, formMethod, defaultShouldRevalidate }) => {
          if (!formMethod && currentUrl.pathname === nextUrl.pathname && currentUrl.search !== nextUrl.search) {
            const prev = new URLSearchParams(currentUrl.search)
            const next = new URLSearchParams(nextUrl.search)
            const tabChanged = prev.get('tab') !== next.get('tab')
            prev.delete('tab')
            next.delete('tab')
            if (tabChanged && prev.toString() === next.toString()) return false
          }
          return defaultShouldRevalidate
        },
        ErrorBoundary: RouteErrorPage,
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
