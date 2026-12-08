import type { QueryClient } from '@tanstack/react-query'
import {
  createRootRouteWithContext,
  createRoute,
  createRouter,
  lazyRouteComponent,
  Outlet,
  redirect,
  type RouteComponent,
  type RouterHistory,
} from '@tanstack/react-router'

import { ApiError } from '@/api/client'
import { AccessDeniedError, requireMenu } from '@/features/access/forbidden'
import { MENU_ROUTES, type MenuCode } from '@/features/access/menu'
import { faceStatusQuery } from '@/features/attendance/face/face-api'
import { FACE_ENROLLMENT_PATH } from '@/features/attendance/face/face-paths'
import { LOGIN_NOTICES, type LoginNotice, validateNextSearch } from '@/features/auth/redirect'
import { meQueryOptions, tenantQueryOptions } from '@/features/auth/session'
import { validateEmployeeDetailSearch } from '@/features/employee/detail/employee-tabs'
import {
  validateEmployeeCreateSearch,
  validateEmployeeEditSearch,
} from '@/features/employee/form/employee-form-search'
import { canCreateEmployee } from '@/features/employee/form/employee-form-values'
import { validateEmployeeImportSearch } from '@/features/employee/import/import-search'
import { validateEmployeeListSearch } from '@/features/employee/list/employee-list-search'
import { validateOrgSearch } from '@/features/org/org-tabs'
import { validateSettingsSearch } from '@/features/settings/settings-tabs'

import { AppLayout } from './app-layout'
import { HomePage } from './home-page'
import { MenuPlaceholderPage } from './menu-placeholder-page'
import { NotFoundPage } from './not-found-page'
import { PageError } from './page-error'
import { RouteError } from './route-error'

// Halaman di luar AppShell dimuat terpisah dari chunk utama (code splitting per route).
const authRoute = (
  name: 'LoginRoute' | 'VerifyRoute' | 'SetupRoute' | 'ForgotRoute' | 'ResetRoute' | 'InviteRoute',
) => lazyRouteComponent(() => import('./route-components'), name)

export interface RouterContext {
  queryClient: QueryClient
}

const rootRoute = createRootRouteWithContext<RouterContext>()({
  component: Outlet,
  notFoundComponent: NotFoundPage,
})

const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/masuk',
  validateSearch: (
    search: Record<string, unknown>,
  ): { next?: string | undefined; notice?: LoginNotice | undefined } => ({
    ...validateNextSearch(search),
    notice: LOGIN_NOTICES.find((value) => value === search.notice),
  }),
  // Subdomain tidak dikenal (404 dari /auth/tenant) ditampilkan sebagai "Perusahaan tidak
  // ditemukan". Pengguna yang sudah login langsung diteruskan. Gangguan lain tidak menghalangi
  // form login: nama perusahaan saja yang tidak tampil.
  beforeLoad: async ({ context, search }) => {
    const [tenant, user] = await Promise.allSettled([
      context.queryClient.query(tenantQueryOptions),
      context.queryClient.query(meQueryOptions),
    ])
    if (
      tenant.status === 'rejected' &&
      tenant.reason instanceof ApiError &&
      tenant.reason.status === 404
    ) {
      throw tenant.reason
    }
    if (user.status === 'fulfilled' && user.value) {
      // eslint-disable-next-line @typescript-eslint/only-throw-error -- redirect TanStack Router dilempar sebagai objek
      throw redirect({ href: search.next ?? '/', replace: true })
    }
  },
  errorComponent: RouteError,
  component: authRoute('LoginRoute'),
})

const verifyRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/masuk/verifikasi',
  validateSearch: validateNextSearch,
  component: authRoute('VerifyRoute'),
})

const setupRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/masuk/aktifkan-2fa',
  validateSearch: validateNextSearch,
  component: authRoute('SetupRoute'),
})

const forgotRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/lupa-password',
  component: authRoute('ForgotRoute'),
})

// Tautan email memakai fragment (`#token=...`) agar token tidak tercatat di log server/proxy.
const resetRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/atur-ulang-password',
  component: authRoute('ResetRoute'),
})

const inviteRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/undangan',
  component: authRoute('InviteRoute'),
})

const statusRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/status-sistem',
  component: lazyRouteComponent(
    () => import('@/features/system-status/system-status-page'),
    'SystemStatusPage',
  ),
})

/**
 * Guard semua halaman setelah login: `GET /auth/me`; belum login (401) diarahkan ke /masuk
 * dengan `next` = alamat yang dibuka agar pengguna kembali ke sana setelah masuk. Semua route
 * anaknya dirender di dalam AppShell (`AppLayout`); error halaman anak juga tampil di dalam shell.
 */
export const appRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: 'app',
  beforeLoad: async ({ context, location }) => {
    const user = await context.queryClient.query(meQueryOptions)
    if (!user) {
      // eslint-disable-next-line @typescript-eslint/only-throw-error -- redirect TanStack Router dilempar sebagai objek
      throw redirect({ to: '/masuk', search: validateNextSearch({ next: location.href }) })
    }
    return { user }
  },
  errorComponent: RouteError,
  component: AppLayout,
})

/** Beranda (`/`) terbuka untuk semua pengguna yang masuk; lihat `MENU_ROUTES.home`. */
const homeRoute = createRoute({
  getParentRoute: () => appRoute,
  path: MENU_ROUTES.home.path,
  component: HomePage,
})

/**
 * Route halaman modul untuk menu `code`: path dari `MENU_ROUTES`, dan guard yang menolak
 * (`AccessDeniedError` → "Tidak punya akses") bila `code` tidak ada di `me.menu`. Guard berjalan
 * sebelum loader dan komponen, jadi data modul yang ditolak tidak pernah diminta. Route anak
 * (mis. `/karyawan/$employeeId`) ikut terjaga karena `beforeLoad` induk selalu berjalan lebih dulu.
 */
// TCode menjaga path tiap route sebagai literal (mis. '/karyawan'), bukan gabungan semua path.
// eslint-disable-next-line @typescript-eslint/no-unnecessary-type-parameters
function createMenuRoute<TCode extends Exclude<MenuCode, 'home'>>(
  code: TCode,
  component: RouteComponent,
) {
  return createRoute({
    getParentRoute: () => appRoute,
    path: MENU_ROUTES[code].path,
    beforeLoad: ({ context }) => {
      requireMenu(context.user, code)
    },
    component,
  })
}

function placeholder(code: MenuCode) {
  return function Placeholder() {
    return <MenuPlaceholderPage code={code} />
  }
}

/** O01 Organisasi: tab aktif di search param (`/organisasi?tab=cabang`). */
const organizationRoute = createRoute({
  getParentRoute: () => appRoute,
  path: MENU_ROUTES.organization.path,
  validateSearch: validateOrgSearch,
  beforeLoad: ({ context }) => {
    requireMenu(context.user, 'organization')
  },
  component: lazyRouteComponent(
    () => import('@/features/org/organization-page'),
    'OrganizationPage',
  ),
})

/**
 * K02 Detail karyawan (`/karyawan/{id}?tab=gaji`): dijaga menu `employees` seperti K01. Didaftarkan
 * langsung di bawah `appRoute` (bukan anak route daftar) agar halaman daftar tidak perlu
 * `<Outlet>`; guard menunya sama.
 */
const employeeDetailRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/karyawan/$employeeId',
  validateSearch: validateEmployeeDetailSearch,
  beforeLoad: ({ context }) => {
    requireMenu(context.user, 'employees')
  },
  component: lazyRouteComponent(
    () => import('@/features/employee/detail/employee-detail-page'),
    'EmployeeDetailPage',
  ),
})

/**
 * K03 Tambah karyawan (`/karyawan/baru?draf=<id>`): hanya `employees.manage` (Super Admin, HR
 * Admin); peran lain melihat "Tidak punya akses". Path statis `baru` menang atas `$employeeId`.
 */
const employeeCreateRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/karyawan/baru',
  validateSearch: validateEmployeeCreateSearch,
  beforeLoad: ({ context }) => {
    requireMenu(context.user, 'employees')
    if (!canCreateEmployee(context.user)) throw new AccessDeniedError('employees')
  },
  component: lazyRouteComponent(
    () => import('@/features/employee/form/employee-form-page'),
    'EmployeeCreatePage',
  ),
})

/**
 * K04 Impor karyawan (`/karyawan/impor`): hanya `employees.manage` seperti K03. Path statis
 * `impor` menang atas `$employeeId`.
 */
const employeeImportRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/karyawan/impor',
  validateSearch: validateEmployeeImportSearch,
  beforeLoad: ({ context }) => {
    requireMenu(context.user, 'employees')
    if (!canCreateEmployee(context.user)) throw new AccessDeniedError('employees')
  },
  component: lazyRouteComponent(
    () => import('@/features/employee/import/employee-import-page'),
    'EmployeeImportPage',
  ),
})

/** K03 Ubah karyawan (`/karyawan/{id}/ubah?langkah=3`); tombol dan isi mengikuti `access.edit`. */
const employeeEditRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/karyawan/$employeeId/ubah',
  validateSearch: validateEmployeeEditSearch,
  beforeLoad: ({ context }) => {
    requireMenu(context.user, 'employees')
  },
  component: lazyRouteComponent(
    () => import('@/features/employee/form/employee-form-page'),
    'EmployeeEditPage',
  ),
})

/**
 * T04 Daftarkan wajah (`/clock-in/daftar-wajah`): consent biometrik, rekam 3 pose, status dan
 * cabut persetujuan. Dijaga menu `clock_in` (izin `me.clock_in`, Self) seperti layar clock-in;
 * path di bawah `/clock-in` agar menu Clock-in tetap aktif di sidebar.
 */
const faceEnrollmentRoute = createRoute({
  getParentRoute: () => appRoute,
  path: FACE_ENROLLMENT_PATH,
  beforeLoad: ({ context }) => {
    requireMenu(context.user, 'clock_in')
  },
  component: lazyRouteComponent(
    () => import('@/features/attendance/face/face-enrollment-page'),
    'FaceEnrollmentPage',
  ),
})

/** Ganti `placeholder(...)` dengan halaman modul saat modulnya dibangun. */
export const menuRoutes = {
  // T01 menyusul di HRIS-017. Selama wajah belum terdaftar, Clock-in membuka T04 Daftarkan wajah.
  clock_in: createRoute({
    getParentRoute: () => appRoute,
    path: MENU_ROUTES.clock_in.path,
    beforeLoad: async ({ context }) => {
      requireMenu(context.user, 'clock_in')
      // Status gagal dimuat (jaringan, 403) tidak menghalangi layar clock-in.
      const status = await context.queryClient.query(faceStatusQuery).catch(() => null)
      if (status && !status.enrolled) {
        // eslint-disable-next-line @typescript-eslint/only-throw-error -- redirect TanStack Router dilempar sebagai objek
        throw redirect({ to: FACE_ENROLLMENT_PATH, replace: true })
      }
    },
    component: placeholder('clock_in'),
  }),
  my_attendance: createMenuRoute('my_attendance', placeholder('my_attendance')),
  my_leave: createMenuRoute('my_leave', placeholder('my_leave')),
  my_payslips: createMenuRoute('my_payslips', placeholder('my_payslips')),
  my_profile: createMenuRoute('my_profile', placeholder('my_profile')),
  hr_dashboard: createMenuRoute('hr_dashboard', placeholder('hr_dashboard')),
  // K01 Daftar karyawan: filter, pencarian, dan sort di search param (HRIS-009).
  employees: createRoute({
    getParentRoute: () => appRoute,
    path: MENU_ROUTES.employees.path,
    validateSearch: validateEmployeeListSearch,
    beforeLoad: ({ context }) => {
      requireMenu(context.user, 'employees')
    },
    component: lazyRouteComponent(
      () => import('@/features/employee/list/employee-list-page'),
      'EmployeeListPage',
    ),
  }),
  organization: organizationRoute,
  attendance_recap: createMenuRoute('attendance_recap', placeholder('attendance_recap')),
  approvals: createMenuRoute('approvals', placeholder('approvals')),
  payroll: createMenuRoute('payroll', placeholder('payroll')),
  reports: createMenuRoute('reports', placeholder('reports')),
  // S01–S03: bagian aktif dan tahun kalender libur di search param (`?tab=hari-libur&tahun=2027`).
  settings: createRoute({
    getParentRoute: () => appRoute,
    path: MENU_ROUTES.settings.path,
    validateSearch: validateSettingsSearch,
    beforeLoad: ({ context }) => {
      requireMenu(context.user, 'settings')
    },
    component: lazyRouteComponent(
      () => import('@/features/settings/settings-page'),
      'SettingsPage',
    ),
  }),
  audit_log: createMenuRoute('audit_log', placeholder('audit_log')),
}

/**
 * Galeri komponen bersama dengan contoh state loading/kosong/error (`/dev/komponen`). Hanya di
 * build dev (`pnpm dev`): di build produksi cabang ini dibuang beserta chunk galerinya, dan
 * route-nya tidak pernah ada di menu.
 */
const devRoutes = import.meta.env.DEV
  ? [
      createRoute({
        getParentRoute: () => appRoute,
        path: '/dev/komponen',
        component: lazyRouteComponent(() => import('@/dev/component-gallery'), 'ComponentGallery'),
      }),
    ]
  : []

const routeTree = rootRoute.addChildren([
  loginRoute,
  verifyRoute,
  setupRoute,
  forgotRoute,
  resetRoute,
  inviteRoute,
  statusRoute,
  appRoute.addChildren([
    homeRoute,
    menuRoutes.clock_in,
    faceEnrollmentRoute,
    menuRoutes.my_attendance,
    menuRoutes.my_leave,
    menuRoutes.my_payslips,
    menuRoutes.my_profile,
    menuRoutes.hr_dashboard,
    menuRoutes.employees,
    employeeDetailRoute,
    employeeCreateRoute,
    employeeImportRoute,
    employeeEditRoute,
    menuRoutes.organization,
    menuRoutes.attendance_recap,
    menuRoutes.approvals,
    menuRoutes.payroll,
    menuRoutes.reports,
    menuRoutes.settings,
    menuRoutes.audit_log,
    ...devRoutes,
  ]),
])

/** `history` diisi di test (memory history); default riwayat browser. */
export function createAppRouter(queryClient: QueryClient, history?: RouterHistory) {
  return createRouter({
    routeTree,
    context: { queryClient },
    defaultPreload: 'intent',
    // Data sesi dikelola TanStack Query; router tidak menyimpan cache preload sendiri.
    defaultPreloadStaleTime: 0,
    // Error di halaman (termasuk 403 dari query/mutation, lihat query-client.ts) ditangkap per
    // route; penolakan hak akses tampil sebagai "Tidak punya akses".
    defaultErrorComponent: PageError,
    ...(history ? { history } : {}),
  })
}

export type AppRouter = ReturnType<typeof createAppRouter>

declare module '@tanstack/react-router' {
  interface Register {
    router: AppRouter
  }
}
