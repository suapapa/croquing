import { useEffect, useMemo, useRef, useState } from 'react'
import { uploadRoundDrawing } from '../../api/drawingApi'
import { useAuth } from '../../contexts/authContextValue'
import { t } from '../../lib/i18n'
import type { Drawing } from '../../types/drawing'

interface DrawingUploadBoxProps {
  lobbyId: string
  roundNumber: number
  hasMyDrawing: boolean
  onUploaded: (drawing: Drawing) => void
}

export function DrawingUploadBox({
  lobbyId,
  roundNumber,
  hasMyDrawing,
  onUploaded,
}: DrawingUploadBoxProps) {
  const { authenticated, isSuspended, oidcEnabled, login } = useAuth()
  const [selectedFile, setSelectedFile] = useState<File | null>(null)
  const [caption, setCaption] = useState('')
  const [uploading, setUploading] = useState(false)
  const [dragging, setDragging] = useState(false)
  const [statusMessage, setStatusMessage] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const fileInputRef = useRef<HTMLInputElement>(null)

  const previewUrl = useMemo(
    () => (selectedFile ? URL.createObjectURL(selectedFile) : null),
    [selectedFile],
  )

  useEffect(() => {
    if (!previewUrl) return
    return () => {
      URL.revokeObjectURL(previewUrl)
    }
  }, [previewUrl])

  if (!authenticated) {
    return (
      <section className="drawing-upload drawing-upload--guest">
        <p>{t('auth.loginRequired')}</p>
        {oidcEnabled ? (
          <button
            type="button"
            className="button button--primary"
            onClick={() => login()}
          >
            {t('auth.signIn')}
          </button>
        ) : null}
      </section>
    )
  }

  if (isSuspended) {
    return null
  }

  function handleFilePick(file: File | null | undefined) {
    if (!file) return
    setSelectedFile(file)
    setError(null)
    setStatusMessage(null)
  }

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    if (!selectedFile || uploading) return
    setUploading(true)
    setError(null)
    setStatusMessage(null)

    try {
      const res = await uploadRoundDrawing(
        lobbyId,
        roundNumber,
        selectedFile,
        caption,
      )
      onUploaded(res.drawing)
      setSelectedFile(null)
      setCaption('')
      if (fileInputRef.current) {
        fileInputRef.current.value = ''
      }
      setStatusMessage(t('drawing.uploadSuccess'))
    } catch (err) {
      setError(err instanceof Error ? err.message : t('drawing.uploadFailed'))
    } finally {
      setUploading(false)
    }
  }

  return (
    <form
      className={`drawing-upload${dragging ? ' drawing-upload--dragging' : ''}`}
      onSubmit={(e) => void handleSubmit(e)}
      onDragOver={(e) => {
        e.preventDefault()
        setDragging(true)
      }}
      onDragLeave={() => setDragging(false)}
      onDrop={(e) => {
        e.preventDefault()
        setDragging(false)
        handleFilePick(e.dataTransfer.files?.[0])
      }}
    >
      <div className="drawing-upload__header">
        <div>
          <h3>{t('drawing.uploadTitle', { round: roundNumber })}</h3>
          <p>{t('drawing.uploadDesc')}</p>
        </div>
        <button
          type="button"
          className="button button--secondary"
          onClick={() => fileInputRef.current?.click()}
        >
          {hasMyDrawing ? t('drawing.replaceFile') : t('drawing.chooseFile')}
        </button>
        <input
          ref={fileInputRef}
          type="file"
          accept="image/jpeg,image/png,image/webp"
          className="sr-only"
          onChange={(e) => handleFilePick(e.target.files?.[0])}
        />
      </div>

      {previewUrl ? (
        <div className="drawing-upload__preview-row">
          <img
            src={previewUrl}
            alt=""
            className="drawing-upload__preview-img"
          />
          <div className="drawing-upload__preview-controls">
            <input
              type="text"
              value={caption}
              onChange={(e) => setCaption(e.target.value)}
              placeholder={t('drawing.captionPlaceholder')}
              maxLength={200}
              className="drawing-upload__caption"
            />
            <div className="drawing-upload__preview-actions">
              <button
                type="button"
                className="button button--ghost"
                onClick={() => {
                  setSelectedFile(null)
                  if (fileInputRef.current) fileInputRef.current.value = ''
                }}
              >
                {t('auth.cancel')}
              </button>
              <button
                type="submit"
                className="button button--primary"
                disabled={uploading}
              >
                {uploading ? t('drawing.uploading') : t('drawing.uploadAction')}
              </button>
            </div>
          </div>
        </div>
      ) : null}

      {statusMessage ? (
        <p className="form-feedback form-feedback--success" role="status">
          {statusMessage}
        </p>
      ) : null}
      {error ? (
        <p className="form-feedback form-feedback--error" role="alert">
          {error}
        </p>
      ) : null}
    </form>
  )
}
