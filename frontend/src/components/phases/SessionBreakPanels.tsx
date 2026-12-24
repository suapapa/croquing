import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { getLobbyGallery } from '../../api/drawingApi'
import { useAuth } from '../../contexts/authContextValue'
import { t } from '../../lib/i18n'
import type { SequencedWsEvent } from '../../pages/LobbyPage'
import type {
  Drawing,
  DrawingAddedEvent,
  DrawingDeletedEvent,
  GalleryRound,
  ReactionUpdatedEvent,
} from '../../types/drawing'
import type { LobbySnapshot } from '../../types/lobby'
import { DrawingUploadBox } from '../drawings/DrawingUploadBox'
import { RoundDrawingGallery } from '../drawings/RoundDrawingGallery'
import { RoundDurationPicker } from '../RoundDurationPicker'

function applyWsEventToRounds(
  rounds: GalleryRound[],
  event: SequencedWsEvent | null | undefined,
): GalleryRound[] {
  if (!event) return rounds
  const { type, payload } = event.envelope

  if (type === 'drawing_added') {
    const data = payload as DrawingAddedEvent
    if (!data?.drawing) return rounds
    const exists = rounds.some((r) => r.round_number === data.round_number)
    const nextRounds = exists
      ? rounds
      : [...rounds, { round_number: data.round_number, drawings: [] }]
    return nextRounds.map((r) => {
      if (r.round_number !== data.round_number) return r
      const existingSame = r.drawings.find((d) => d.id === data.drawing.id)
      const merged: Drawing = existingSame
        ? { ...data.drawing, my_reactions: existingSame.my_reactions }
        : data.drawing
      const filtered = r.drawings.filter(
        (d) => d.user_id !== merged.user_id && d.id !== merged.id,
      )
      return { ...r, drawings: [...filtered, merged] }
    })
  }

  if (type === 'drawing_deleted') {
    const data = payload as DrawingDeletedEvent
    return rounds.map((r) => ({
      ...r,
      drawings: r.drawings.filter((d) => d.id !== data.drawing_id),
    }))
  }

  if (type === 'reaction_updated') {
    const data = payload as ReactionUpdatedEvent
    return rounds.map((r) => ({
      ...r,
      drawings: r.drawings.map((d) =>
        d.id === data.drawing_id ? { ...d, reactions: data.counts } : d,
      ),
    }))
  }

  return rounds
}

interface BetweenPanelProps {
  lobbyId: string
  snapshot: LobbySnapshot
  isAdmin: boolean
  lastWsEvent?: SequencedWsEvent | null
}

export function BetweenPanel({
  lobbyId,
  snapshot,
  isAdmin,
  lastWsEvent,
}: BetweenPanelProps) {
  const { user } = useAuth()
  const roundNumber = Math.max(1, snapshot.current_round)
  const isLastRound =
    snapshot.total_rounds > 0 && snapshot.current_round >= snapshot.total_rounds
  const [rounds, setRounds] = useState<GalleryRound[]>([])
  const [appliedSeq, setAppliedSeq] = useState(0)

  useEffect(() => {
    let cancelled = false
    getLobbyGallery(lobbyId)
      .then((res) => {
        if (!cancelled) {
          setRounds(res.rounds)
        }
      })
      .catch(() => {
        // Gallery is optional when backend runs without drawing store.
      })
    return () => {
      cancelled = true
    }
  }, [lobbyId, roundNumber])

  const syncedRounds =
    lastWsEvent && lastWsEvent.seq !== appliedSeq
      ? applyWsEventToRounds(rounds, lastWsEvent)
      : rounds

  useEffect(() => {
    if (!lastWsEvent || lastWsEvent.seq === appliedSeq) return
    const timer = window.setTimeout(() => {
      setRounds((prev) => applyWsEventToRounds(prev, lastWsEvent))
      setAppliedSeq(lastWsEvent.seq)
    }, 0)
    return () => window.clearTimeout(timer)
  }, [lastWsEvent, appliedSeq])

  const currentRoundData = syncedRounds.find(
    (r) => r.round_number === roundNumber,
  )
  const drawings = currentRoundData?.drawings ?? []
  const hasMyDrawing = Boolean(
    user && drawings.some((d) => d.user_id === user.id),
  )

  const handleUploaded = useCallback((uploaded: Drawing) => {
    setRounds((prev) => {
      const exists = prev.some((r) => r.round_number === uploaded.round_number)
      const base = exists
        ? prev
        : [...prev, { round_number: uploaded.round_number, drawings: [] }]
      return base.map((r) => {
        if (r.round_number !== uploaded.round_number) return r
        const filtered = r.drawings.filter(
          (d) => d.user_id !== uploaded.user_id && d.id !== uploaded.id,
        )
        return { ...r, drawings: [...filtered, uploaded] }
      })
    })
  }, [])

  const handleReactionUpdated = useCallback(
    (
      drawingId: string,
      counts: Record<string, number>,
      myReactions: string[],
    ) => {
      setRounds((prev) =>
        prev.map((r) => ({
          ...r,
          drawings: r.drawings.map((d) =>
            d.id === drawingId
              ? { ...d, reactions: counts, my_reactions: myReactions }
              : d,
          ),
        })),
      )
    },
    [],
  )

  const handleDeleted = useCallback((drawingId: string) => {
    setRounds((prev) =>
      prev.map((r) => ({
        ...r,
        drawings: r.drawings.filter((d) => d.id !== drawingId),
      })),
    )
  }, [])

  return (
    <section className="phase-panel phase-panel--between" aria-live="polite">
      <div className="between-panel__card">
        <h2>
          {isLastRound ? t('break.lastRoundHeading') : t('break.takeBreather')}
        </h2>
        <p>{isLastRound ? t('break.lastRoundHint') : t('break.hiddenDesc')}</p>
        {snapshot.total_rounds > 0 ? (
          <p className="between-panel__round">
            {t('break.completedRound', {
              current: snapshot.current_round,
              total: snapshot.total_rounds,
            })}
          </p>
        ) : null}
        {!isLastRound ? (
          <RoundDurationPicker
            lobbyId={lobbyId}
            minutes={snapshot.draw_duration_minutes}
            isAdmin={isAdmin}
          />
        ) : null}
      </div>

      {snapshot.total_rounds > 0 ? (
        <div className="between-panel__gallery-stack">
          <DrawingUploadBox
            lobbyId={lobbyId}
            roundNumber={roundNumber}
            hasMyDrawing={hasMyDrawing}
            onUploaded={handleUploaded}
          />
          <RoundDrawingGallery
            roundNumber={roundNumber}
            drawings={drawings}
            reference={currentRoundData?.reference}
            onReactionUpdated={handleReactionUpdated}
            onDeleted={handleDeleted}
          />
        </div>
      ) : null}
    </section>
  )
}

interface FinishedPanelProps {
  lobbyId: string
  snapshot: LobbySnapshot
  lastWsEvent?: SequencedWsEvent | null
}

export function FinishedPanel({
  lobbyId,
  snapshot,
  lastWsEvent,
}: FinishedPanelProps) {
  const { user } = useAuth()
  const downloadHref = `/api/lobbies/${encodeURIComponent(lobbyId)}/photos/download`
  const [rounds, setRounds] = useState<GalleryRound[]>([])
  const [activeRound, setActiveRound] = useState(1)
  const [appliedSeq, setAppliedSeq] = useState(0)

  useEffect(() => {
    let cancelled = false
    getLobbyGallery(lobbyId)
      .then((res) => {
        if (!cancelled) {
          setRounds(res.rounds)
        }
      })
      .catch(() => {
        // Ignore if drawing store unavailable.
      })
    return () => {
      cancelled = true
    }
  }, [lobbyId])

  useEffect(() => {
    if (!lastWsEvent || lastWsEvent.seq === appliedSeq) return
    const timer = window.setTimeout(() => {
      setRounds((prev) => applyWsEventToRounds(prev, lastWsEvent))
      setAppliedSeq(lastWsEvent.seq)
    }, 0)
    return () => window.clearTimeout(timer)
  }, [lastWsEvent, appliedSeq])

  const selectedRound =
    rounds.find((r) => r.round_number === activeRound) ?? rounds[0]
  const currentRoundNumber = selectedRound?.round_number ?? activeRound
  const drawings = selectedRound?.drawings ?? []
  const hasMyDrawing = Boolean(
    user && drawings.some((d) => d.user_id === user.id),
  )

  const handleUploaded = useCallback((uploaded: Drawing) => {
    setRounds((prev) => {
      const exists = prev.some((r) => r.round_number === uploaded.round_number)
      const base = exists
        ? prev
        : [...prev, { round_number: uploaded.round_number, drawings: [] }]
      return base.map((r) => {
        if (r.round_number !== uploaded.round_number) return r
        const filtered = r.drawings.filter(
          (d) => d.user_id !== uploaded.user_id && d.id !== uploaded.id,
        )
        return { ...r, drawings: [...filtered, uploaded] }
      })
    })
  }, [])

  const handleReactionUpdated = useCallback(
    (
      drawingId: string,
      counts: Record<string, number>,
      myReactions: string[],
    ) => {
      setRounds((prev) =>
        prev.map((r) => ({
          ...r,
          drawings: r.drawings.map((d) =>
            d.id === drawingId
              ? { ...d, reactions: counts, my_reactions: myReactions }
              : d,
          ),
        })),
      )
    },
    [],
  )

  const handleDeleted = useCallback((drawingId: string) => {
    setRounds((prev) =>
      prev.map((r) => ({
        ...r,
        drawings: r.drawings.filter((d) => d.id !== drawingId),
      })),
    )
  }, [])

  return (
    <section className="phase-panel phase-panel--finished" aria-live="polite">
      <div className="finished-panel__card">
        <h2>{t('break.sessionFinished')}</h2>
        <p>
          {snapshot.total_rounds === 1
            ? t('break.completedRoundsDesc', { count: snapshot.total_rounds })
            : t('break.completedRoundsDescPlural', {
                count: snapshot.total_rounds,
              })}
        </p>
        <div className="finished-panel__actions">
          {snapshot.total_rounds > 0 ? (
            <>
              <Link
                to={`/lobby/${encodeURIComponent(lobbyId)}/gallery`}
                className="button button--primary"
              >
                {t('gallery.openFull')}
              </Link>
              <a
                className="button button--secondary"
                href={downloadHref}
                download
              >
                {t('break.downloadPhotos')}
              </a>
            </>
          ) : null}
          <Link to="/" className="button button--secondary">
            {t('lobby.backHome')}
          </Link>
        </div>
      </div>

      {snapshot.total_rounds > 0 ? (
        <div className="between-panel__gallery-stack">
          <div className="round-tabs" role="tablist">
            {Array.from(
              { length: snapshot.total_rounds },
              (_, idx) => idx + 1,
            ).map((num) => (
              <button
                key={num}
                type="button"
                role="tab"
                aria-selected={currentRoundNumber === num}
                className={`round-tabs__tab${
                  currentRoundNumber === num ? ' round-tabs__tab--active' : ''
                }`}
                onClick={() => setActiveRound(num)}
              >
                {t('gallery.roundHeading', { round: num })}
              </button>
            ))}
          </div>

          <DrawingUploadBox
            lobbyId={lobbyId}
            roundNumber={currentRoundNumber}
            hasMyDrawing={hasMyDrawing}
            onUploaded={handleUploaded}
          />

          <RoundDrawingGallery
            roundNumber={currentRoundNumber}
            drawings={drawings}
            reference={selectedRound?.reference}
            onReactionUpdated={handleReactionUpdated}
            onDeleted={handleDeleted}
          />
        </div>
      ) : null}
    </section>
  )
}
