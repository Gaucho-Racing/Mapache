import { queryOptions } from '@tanstack/react-query'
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
