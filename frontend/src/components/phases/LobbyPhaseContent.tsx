import type { LobbySnapshot, Photo } from '../../types/lobby'
import type { SequencedWsEvent } from '../../pages/LobbyPage'
import { DrawingPanel } from './DrawingPanel'
import { PhotoSelectionPanel } from './PhotoSelectionPanel'
import { ReadyPanel } from './ReadyPanel'
import { BetweenPanel, FinishedPanel } from './SessionBreakPanels'

interface LobbyPhaseContentProps {
  lobbyId: string
  snapshot: LobbySnapshot
  serverTimeOffsetMs: number
  isAdmin: boolean
  selectedPhotos: Photo[]
  onSelectionChange: (photos: Photo[]) => void
  lastWsEvent?: SequencedWsEvent | null
}

export function LobbyPhaseContent({
  lobbyId,
  snapshot,
  serverTimeOffsetMs,
  isAdmin,
  selectedPhotos,
  onSelectionChange,
  lastWsEvent,
}: LobbyPhaseContentProps) {
  switch (snapshot.phase) {
    case 'WAITING':
    case 'SELECTING':
      return (
        <PhotoSelectionPanel
          lobbyId={lobbyId}
          snapshot={snapshot}
          selectedPhotos={selectedPhotos}
          onSelectionChange={onSelectionChange}
          isAdmin={isAdmin}
        />
      )
    case 'READY':
      return (
        <ReadyPanel lobbyId={lobbyId} snapshot={snapshot} isAdmin={isAdmin} />
      )
    case 'DRAWING':
      return (
        <DrawingPanel
          snapshot={snapshot}
          serverTimeOffsetMs={serverTimeOffsetMs}
        />
      )
    case 'BETWEEN_ROUNDS':
      return (
        <BetweenPanel
          lobbyId={lobbyId}
          snapshot={snapshot}
          isAdmin={isAdmin}
          lastWsEvent={lastWsEvent}
        />
      )
    case 'FINISHED':
      return (
        <FinishedPanel
          lobbyId={lobbyId}
          snapshot={snapshot}
          lastWsEvent={lastWsEvent}
        />
      )
    default:
      return null
  }
}
