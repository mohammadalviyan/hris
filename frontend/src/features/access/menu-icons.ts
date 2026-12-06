import {
  CalendarCheck,
  CalendarClock,
  ChartColumn,
  ClipboardList,
  Fingerprint,
  House,
  Inbox,
  LayoutDashboard,
  type LucideIcon,
  Network,
  ReceiptText,
  ScrollText,
  Settings,
  UserRound,
  Users,
  Wallet,
} from 'lucide-react'

import type { MenuCode } from './menu'

/** Ikon sidebar per kode menu (garis, 20px di navigasi; docs/design/README.md#ikon). */
export const MENU_ICONS = {
  home: House,
  clock_in: Fingerprint,
  my_attendance: CalendarCheck,
  my_leave: CalendarClock,
  my_payslips: ReceiptText,
  my_profile: UserRound,
  hr_dashboard: LayoutDashboard,
  employees: Users,
  organization: Network,
  attendance_recap: ClipboardList,
  approvals: Inbox,
  payroll: Wallet,
  reports: ChartColumn,
  settings: Settings,
  audit_log: ScrollText,
} as const satisfies Record<MenuCode, LucideIcon>
