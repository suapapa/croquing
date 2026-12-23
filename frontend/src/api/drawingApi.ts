import { getApiBase } from '../config/env'
import { apiRequest } from './client'
import type {
  Drawing,
  EmojiCode,
  GalleryResponse,
  ToggleReactionResponse,
  UserDrawingsPage,
} from '../types/drawing'

export function resolveMediaUrl(url: string): string {
  if (!url) return ''
  if (url.startsWith('http://') || url.startsWith('https://')) {
    return url
  }
  return `${getApiBase()}${url}`
}

export function uploadRoundDrawing(
  lobbyId: string,
  roundNumber: number,
  file: File,
  caption?: string,
): Promise<{ drawing: Drawing }> {
  const form = new FormData()
  form.append('file', file)
  if (caption && caption.trim()) {
    form.append('caption', caption.trim())
  }
  return apiRequest<{ drawing: Drawing }>(
    `/api/lobbies/${encodeURIComponent(lobbyId)}/rounds/${roundNumber}/drawings`,
    {
      method: 'POST',
      body: form,
    },
  )
}

export function listRoundDrawings(
  lobbyId: string,
  roundNumber: number,
): Promise<{ lobby_id: string; round_number: number; drawings: Drawing[] }> {
  return apiRequest(
    `/api/lobbies/${encodeURIComponent(lobbyId)}/rounds/${roundNumber}/drawings`,
  )
}

export function getLobbyGallery(lobbyId: string): Promise<GalleryResponse> {
  return apiRequest<GalleryResponse>(
    `/api/lobbies/${encodeURIComponent(lobbyId)}/gallery`,
  )
}

export function deleteDrawing(
  drawingId: string,
): Promise<{ deleted: boolean; id: string }> {
  return apiRequest(`/api/drawings/${encodeURIComponent(drawingId)}`, {
    method: 'DELETE',
  })
}

export function toggleDrawingReaction(
  drawingId: string,
  emoji: EmojiCode,
): Promise<ToggleReactionResponse> {
  return apiRequest<ToggleReactionResponse>(
    `/api/drawings/${encodeURIComponent(drawingId)}/reactions`,
    {
      method: 'POST',
      body: { emoji },
    },
  )
}

export function listMyDrawings(
  page = 1,
  perPage = 18,
): Promise<UserDrawingsPage> {
  return apiRequest<UserDrawingsPage>(
    `/api/me/drawings?page=${page}&per_page=${perPage}`,
  )
}
