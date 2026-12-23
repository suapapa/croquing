import { useState } from 'react'
import { toggleDrawingReaction } from '../../api/drawingApi'
import { useAuth } from '../../contexts/authContextValue'
import { t } from '../../lib/i18n'
import {
  EMOJI_PALETTE,
  type Drawing,
  type EmojiCode,
} from '../../types/drawing'

interface EmojiReactionBarProps {
  drawing: Drawing
  onUpdated: (
    drawingId: string,
    counts: Record<string, number>,
    myReactions: string[],
  ) => void
}

export function EmojiReactionBar({
  drawing,
  onUpdated,
}: EmojiReactionBarProps) {
  const { authenticated, isSuspended } = useAuth()
  const [busyCode, setBusyCode] = useState<EmojiCode | null>(null)
  const canReact = authenticated && !isSuspended

  async function handleToggle(code: EmojiCode) {
    if (!canReact || busyCode) return
    const hadIt = drawing.my_reactions.includes(code)
    const optimisticMy = hadIt
      ? drawing.my_reactions.filter((c) => c !== code)
      : [...drawing.my_reactions, code]
    const optimisticCounts = { ...drawing.reactions }
    const nextCount = (optimisticCounts[code] || 0) + (hadIt ? -1 : 1)
    if (nextCount <= 0) {
      delete optimisticCounts[code]
    } else {
      optimisticCounts[code] = nextCount
    }

    onUpdated(drawing.id, optimisticCounts, optimisticMy)
    setBusyCode(code)
    try {
      const res = await toggleDrawingReaction(drawing.id, code)
      onUpdated(drawing.id, res.counts, res.my_reactions)
    } catch {
      onUpdated(drawing.id, drawing.reactions, drawing.my_reactions)
    } finally {
      setBusyCode(null)
    }
  }

  return (
    <div className="emoji-bar" role="group" aria-label="Emoji feedback">
      {EMOJI_PALETTE.map((item) => {
        const count = drawing.reactions[item.code] || 0
        const active = drawing.my_reactions.includes(item.code)
        const label = t(item.labelKey)

        return (
          <button
            key={item.code}
            type="button"
            className={`emoji-bar__btn${active ? ' emoji-bar__btn--active' : ''}`}
            onClick={() => void handleToggle(item.code)}
            disabled={!canReact || busyCode === item.code}
            aria-pressed={active}
            aria-label={`${label}${count > 0 ? ` (${count})` : ''}`}
            title={canReact ? label : t('emoji.signInHint')}
          >
            <span className="emoji-bar__symbol" aria-hidden="true">
              {item.symbol}
            </span>
            {count > 0 ? (
              <span className="emoji-bar__count">{count}</span>
            ) : null}
          </button>
        )
      })}
    </div>
  )
}
