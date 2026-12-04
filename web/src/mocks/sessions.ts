import type { SessionRow } from '@/components/dashboard/mock-data'

export const sessionTypes = ['Endurance', 'Autocross', 'Skidpad', 'Acceleration', 'Testing'] as const
export type SessionType = (typeof sessionTypes)[number]

export type Session = {
  id: string
  name: string
  type: SessionType
  location: string
  driver: string
  laps: number
  best: string
  duration: string
  distance: number
  size: number
  status: SessionRow['status']
  date: string
}

const gr26: Omit<Session, 'id'>[] = [
  {
    name: 'Endurance practice',
    type: 'Endurance',
    location: 'Buttonwillow',
    driver: 'A. Rivera',
    laps: 23,
    best: '1:17.2',
    duration: '30:34',
    distance: 21.4,
    size: 6.2,
    status: 'live',
    date: 'Today, 10:42',
  },
  {
    name: 'Autocross run 4',
    type: 'Autocross',
    location: 'Lot 22',
    driver: 'J. Chen',
    laps: 3,
    best: '0:58.9',
    duration: '4:12',
    distance: 2.1,
    size: 0.9,
    status: 'processing',
    date: 'Yesterday, 16:20',
  },
  {
    name: 'Autocross run 3',
    type: 'Autocross',
    location: 'Lot 22',
    driver: 'J. Chen',
    laps: 3,
    best: '0:59.6',
    duration: '4:20',
    distance: 2.1,
    size: 0.9,
    status: 'complete',
    date: 'Yesterday, 15:55',
  },
  {
    name: 'Autocross run 2',
    type: 'Autocross',
    location: 'Lot 22',
    driver: 'S. Delgado',
    laps: 3,
    best: '1:00.8',
    duration: '4:31',
    distance: 2.1,
    size: 1.0,
    status: 'complete',
    date: 'Yesterday, 15:30',
  },
  {
    name: 'Skidpad tuning',
    type: 'Skidpad',
    location: 'Lot 22',
    driver: 'M. Okafor',
    laps: 12,
    best: '0:05.1',
    duration: '9:48',
    distance: 1.6,
    size: 1.8,
    status: 'aborted',
    date: 'Nov 29, 13:10',
  },
  {
    name: 'Brake bedding',
    type: 'Testing',
    location: 'Lot 22',
    driver: 'A. Rivera',
    laps: 6,
    best: '1:21.0',
    duration: '7:02',
    distance: 3.9,
    size: 1.3,
    status: 'complete',
    date: 'Nov 29, 11:05',
  },
  {
    name: 'Accel launch map B',
    type: 'Acceleration',
    location: 'Lot 22',
    driver: 'S. Delgado',
    laps: 8,
    best: '0:04.2',
    duration: '6:15',
    distance: 0.6,
    size: 0.7,
    status: 'complete',
    date: 'Nov 22, 14:40',
  },
  {
    name: 'Accel launch map A',
    type: 'Acceleration',
    location: 'Lot 22',
    driver: 'S. Delgado',
    laps: 8,
    best: '0:04.4',
    duration: '6:02',
    distance: 0.6,
    size: 0.7,
    status: 'complete',
    date: 'Nov 22, 14:05',
  },
  {
    name: 'Endurance full distance',
    type: 'Endurance',
    location: 'Buttonwillow',
    driver: 'J. Chen',
    laps: 28,
    best: '1:17.8',
    duration: '37:51',
    distance: 26.1,
    size: 7.9,
    status: 'complete',
    date: 'Nov 15, 12:30',
  },
  {
    name: 'Cooling validation',
    type: 'Testing',
    location: 'Buttonwillow',
    driver: 'M. Okafor',
    laps: 14,
    best: '1:19.4',
    duration: '19:22',
    distance: 13.0,
    size: 4.1,
    status: 'complete',
    date: 'Nov 15, 10:15',
  },
  {
    name: 'Skidpad baseline',
    type: 'Skidpad',
    location: 'Lot 22',
    driver: 'J. Chen',
    laps: 10,
    best: '0:05.3',
    duration: '8:40',
    distance: 1.3,
    size: 1.5,
    status: 'complete',
    date: 'Nov 8, 15:00',
  },
  {
    name: 'Shakedown',
    type: 'Testing',
    location: 'Lot 22',
    driver: 'A. Rivera',
    laps: 9,
    best: '1:02.7',
    duration: '11:18',
    distance: 4.4,
    size: 2.2,
    status: 'complete',
    date: 'Nov 1, 09:30',
  },
]

const archive = (driver: string[], year: number) =>
  gr26
    .filter((s) => s.status !== 'live' && s.status !== 'processing')
    .map((s, i) => ({
      ...s,
      status: 'complete' as const,
      driver: driver[i % driver.length],
      date: s.date.replace(/^(Yesterday|Today)/, 'Oct 30').replace(/, \d+:\d+$/, `, ${year}`),
    }))

const byVehicle: Record<string, Omit<Session, 'id'>[]> = {
  gr26,
  gr25: archive(['K. Ito', 'L. Moreno', 'J. Chen'], 2025),
  gr24: archive(['K. Ito', 'R. Patel'], 2024),
}

export function sessionsFor(vehicle: string): Session[] {
  return (byVehicle[vehicle] ?? []).map((s, i) => ({ ...s, id: `${vehicle}-${i}` }))
}

const DAYS = 7
export const activityWeeks = 26

// Laps per day for the last 26 weeks ending this week, row-major by weekday (Monday first).
export function activityFor(vehicle: string) {
  const offset = vehicle.charCodeAt(3) % 7
  return Array.from({ length: DAYS * activityWeeks }, (_, i) => {
    const day = Math.floor(i / activityWeeks)
    const week = i % activityWeeks
    const hash = Math.abs(Math.sin((i + offset) * 12.9898) * 43758.5453) % 1
    if (vehicle !== 'gr26') return week < 4 && hash > 0.7 ? Math.round(hash * 30) : 0
    if (week === activityWeeks - 1 && day > 4) return 0
    const weekend = day >= 5 ? 2.2 : day === 3 ? 1 : 0.25
    const ramp = 0.35 + (week / activityWeeks) * 0.9
    return hash * weekend * ramp > 0.45 ? Math.round(hash * weekend * ramp * 34) : 0
  })
}

export const activityDays = DAYS

const THIS_MONDAY = new Date(2026, 10, 30)

export function activityDate(day: number, week: number) {
  const date = new Date(THIS_MONDAY)
  date.setDate(date.getDate() - (activityWeeks - 1 - week) * 7 + day)
  return date.toLocaleDateString('en-US', { weekday: 'short', month: 'short', day: 'numeric' })
}
