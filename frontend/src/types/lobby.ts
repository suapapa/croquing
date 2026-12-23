export type LobbyPhase =
  | 'WAITING'
  | 'SELECTING'
  | 'READY'
  | 'DRAWING'
  | 'BETWEEN_ROUNDS'
  | 'FINISHED'

export interface Photo {
  pixabay_id: number
  preview_url: string
  large_image_url: string
  page_url: string
  width: number
  height: number
  user?: string
  user_id?: number
}

export interface LobbySnapshot {
  id: string
  host_user_id?: string
  phase: LobbyPhase
  participant_count: number
  selected_count: number
  current_round: number
  total_rounds: number
  draw_duration_minutes: number
  draw_ends_at?: string
  current_photo?: Photo
  server_time: string
}

export interface CreateLobbyResponse {
  id: string
  admin_token: string
  host_user_id?: string
  join_url: string
}

export interface WsEnvelope<T = unknown> {
  type: string
  payload: T
}
