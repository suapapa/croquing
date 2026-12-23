import type { PublicProfile } from './auth'
import type { LobbyPhase } from './lobby'

export type EmojiCode = 'heart' | 'clap' | 'fire' | 'heart_eyes' | 'sparkles'

export const EMOJI_PALETTE: ReadonlyArray<{
  code: EmojiCode
  symbol: string
  labelKey: string
}> = [
  { code: 'heart', symbol: '❤️', labelKey: 'emoji.heart' },
  { code: 'clap', symbol: '👏', labelKey: 'emoji.clap' },
  { code: 'fire', symbol: '🔥', labelKey: 'emoji.fire' },
  { code: 'heart_eyes', symbol: '😍', labelKey: 'emoji.heart_eyes' },
  { code: 'sparkles', symbol: '✨', labelKey: 'emoji.sparkles' },
]

export interface Drawing {
  id: string
  lobby_id: string
  round_number: number
  user_id: string
  author: PublicProfile
  image_url: string
  thumb_url: string
  mime_type: string
  width: number
  height: number
  size_bytes: number
  caption: string
  reactions: Record<string, number>
  my_reactions: string[]
  created_at: string
  updated_at: string
}

export interface RoundReference {
  lobby_id: string
  round_number: number
  pixabay_id: number
  preview_url: string
  large_image_url: string
  page_url: string
  width: number
  height: number
  photographer?: string
}

export interface UserDrawingItem extends Drawing {
  reference?: RoundReference
}

export interface UserDrawingsPage {
  drawings: UserDrawingItem[]
  total: number
  page: number
  per_page: number
}

export interface GalleryRound {
  round_number: number
  reference?: RoundReference
  drawings: Drawing[]
}

export interface GalleryResponse {
  lobby_id: string
  phase: LobbyPhase
  total_rounds: number
  rounds: GalleryRound[]
}

export interface ToggleReactionResponse {
  drawing_id: string
  lobby_id: string
  round_number: number
  emoji: EmojiCode
  added: boolean
  counts: Record<string, number>
  my_reactions: string[]
}

export interface DrawingAddedEvent {
  round_number: number
  drawing: Drawing
}

export interface DrawingDeletedEvent {
  round_number: number
  drawing_id: string
}

export interface ReactionUpdatedEvent {
  round_number: number
  drawing_id: string
  counts: Record<string, number>
}
