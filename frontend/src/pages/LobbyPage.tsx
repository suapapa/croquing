import { useCallback, useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { getLobby } from '../api/lobbyApi'
import { AdminControls } from '../components/admin/AdminControls'
import { LobbyLayout } from '../components/layout/LobbyLayout'
import { LobbyPhaseContent } from '../components/phases/LobbyPhaseContent'
import { useAuth } from '../contexts/authContextValue'
import { useLobbySocket } from '../hooks/useLobbySocket'
import { isLobbyAdmin } from '../lib/adminStorage'
import { t } from '../lib/i18n'
import type { LobbySnapshot, Photo, WsEnvelope } from '../types/lobby'

export interface SequencedWsEvent {
  seq: number
  envelope: WsEnvelope
}

export function LobbyPage() {
  const { id } = useParams<{ id: string }>()
  const { user } = useAuth()
  const [lastWsEvent, setLastWsEvent] = useState<SequencedWsEvent | null>(null)
  const handleWsEvent = useCallback((envelope: WsEnvelope) => {
    setLastWsEvent((prev) => ({ seq: (prev?.seq ?? 0) + 1, envelope }))
  }, [])
  const { snapshot: wsSnapshot, status, serverTimeOffsetMs, error } =
    useLobbySocket(id, handleWsEvent)
  const [archivedSnapshot, setArchivedSnapshot] =
    useState<LobbySnapshot | null>(null)
  const [selectedPhotos, setSelectedPhotos] = useState<Photo[]>([])

  useEffect(() => {
    if (!id || wsSnapshot) {
      return
    }
    let cancelled = false
    void getLobby(id)
      .then((snap) => {
        if (!cancelled) {
          setArchivedSnapshot(snap)
        }
      })
      .catch(() => {
        // Live lobby WS handles active sessions; ignore if not found.
      })
    return () => {
      cancelled = true
    }
  }, [id, wsSnapshot])

  const snapshot = wsSnapshot ?? archivedSnapshot
  const isHostOrSiteAdmin = Boolean(
    user &&
      user.status === 'active' &&
      (user.role === 'admin' ||
        (snapshot?.host_user_id && snapshot.host_user_id === user.id)),
  )
  const isAdmin = isHostOrSiteAdmin || (id ? isLobbyAdmin(id) : false)
  const isDrawing = snapshot?.phase === 'DRAWING'

  if (!id) {
    return (
      <main className="lobby-page">
        <p>{t('lobby.invalidLink')}</p>
        <Link to="/">{t('lobby.backHome')}</Link>
      </main>
    )
  }

  return (
    <main className={`lobby-page${isDrawing ? ' lobby-page--drawing' : ''}`}>
      <LobbyLayout
        lobbyId={id}
        isAdmin={isAdmin}
        snapshot={snapshot}
        connectionStatus={wsSnapshot ? status : archivedSnapshot ? 'connected' : status}
        connectionError={wsSnapshot ? error : archivedSnapshot ? null : error}
      >
        {isAdmin && snapshot ? (
          <AdminControls lobbyId={id} snapshot={snapshot} />
        ) : null}

        {snapshot ? (
          <LobbyPhaseContent
            lobbyId={id}
            snapshot={snapshot}
            serverTimeOffsetMs={serverTimeOffsetMs}
            isAdmin={isAdmin}
            selectedPhotos={selectedPhotos}
            onSelectionChange={setSelectedPhotos}
            lastWsEvent={lastWsEvent}
          />
        ) : null}
      </LobbyLayout>
    </main>
  )
}
