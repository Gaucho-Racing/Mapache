import { queryOptions } from '@tanstack/react-query'
import type { Fragment } from 'hls.js'
import { request } from '@/lib/api'

export type Video = {
  id: string
  org_id: string
  vehicle_id: string
  device_id: string
  codec: 'h264' | 'hevc'
  width: number
  height: number
  started_at: string
  ended_at: string | null
  timed_out_at: string | null
  created_at: string
  recording: boolean
  segments_uploaded: number
  duration_us: number
}

const orgPath = (orgId: string) => `/media/orgs/${encodeURIComponent(orgId)}`

export const videosQuery = (orgId: string, vehicleId: string) =>
  queryOptions({
    queryKey: ['media', orgId, 'vehicles', vehicleId, 'videos'],
    queryFn: () =>
      request<Video[]>('GET', `${orgPath(orgId)}/vehicles/${encodeURIComponent(vehicleId)}/videos?limit=100`),
    refetchInterval: 15_000,
  })

export const videosBetweenQuery = (orgId: string, vehicleId: string, from: string, to: string) =>
  queryOptions({
    queryKey: ['media', orgId, 'vehicles', vehicleId, 'videos', { from, to }],
    queryFn: () => {
      const params = new URLSearchParams({ from, to, limit: '100' })
      return request<Video[]>('GET', `${orgPath(orgId)}/vehicles/${encodeURIComponent(vehicleId)}/videos?${params}`)
    },
  })

// The wall-clock span a video covers so far.
export function videoSpan(v: Video): [number, number] {
  const start = Date.parse(v.started_at)
  return [start, v.ended_at ? Date.parse(v.ended_at) : start + v.duration_us / 1000]
}

// Maps between the player's timeline and the wall clock using each segment's
// program date time, so gaps between segments are handled.
export function videoToWall(fragments: Fragment[], t: number): number | null {
  const frag = fragments.find((f) => t >= f.start && t < f.start + f.duration) ?? fragments.at(-1)
  if (frag?.programDateTime == null) return null
  return frag.programDateTime + (Math.min(t, frag.start + frag.duration) - frag.start) * 1000
}

export function wallToVideo(fragments: Fragment[], ms: number): number | null {
  const stamped = fragments.filter((f) => f.programDateTime != null)
  if (stamped.length === 0) return null
  for (const f of stamped) {
    const start = f.programDateTime!
    if (ms < start) return f.start
    if (ms < start + f.duration * 1000) return f.start + (ms - start) / 1000
  }
  const last = stamped.at(-1)!
  return last.start + last.duration
}

// Served through the gateway untouched, so players fetch it directly with a bearer token.
export const playlistUrl = (orgId: string, videoId: string) =>
  `/api${orgPath(orgId)}/videos/${encodeURIComponent(videoId)}/playlist.m3u8`

export type LiveToken = {
  url: string
  room: string
  identity: string
  token: string
  expires_at: string
}

export const watchLive = (orgId: string, vehicleId: string) =>
  request<LiveToken>('POST', `${orgPath(orgId)}/vehicles/${encodeURIComponent(vehicleId)}/live/watch`)
