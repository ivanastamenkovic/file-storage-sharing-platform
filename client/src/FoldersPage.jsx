import { useCallback, useEffect, useState } from 'react'
import { createFolder, fetchFolderContent, renameFolder } from './api'
import { validateFolderName } from './folderRules'
import { clearSession, getSession } from './session'

function currentFolderId() {
  return new URLSearchParams(window.location.search).get('folder') ?? ''
}

export default function FoldersPage({ onSessionExpired }) {
  const folderId = currentFolderId()

  const [content, setContent] = useState(null)
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState(null)

  const [newName, setNewName] = useState('')
  const [createError, setCreateError] = useState(null)
  const [creating, setCreating] = useState(false)

  const [renamingId, setRenamingId] = useState(null)
  const [renameValue, setRenameValue] = useState('')
  const [renameError, setRenameError] = useState(null)
  const [renaming, setRenaming] = useState(false)

  const load = useCallback(async () => {
    setLoading(true)
    setLoadError(null)

    const session = getSession()
    if (!session) {
      setLoading(false)
      onSessionExpired?.()
      return
    }

    try {
      const data = await fetchFolderContent(session.token, folderId)
      setContent({ folder: data.folder ?? null, folders: data.folders ?? [] })
    } catch (err) {
      if (err.status === 401) {
        clearSession()
        onSessionExpired?.()
      } else {
        setContent(null)
        setLoadError(err.message)
      }
    } finally {
      setLoading(false)
    }
  }, [folderId, onSessionExpired])

  useEffect(() => {
    load()
  }, [load])

  async function handleCreate(event) {
    event.preventDefault()

    const problem = validateFolderName(newName)
    if (problem) {
      setCreateError(problem)
      return
    }

    const session = getSession()
    if (!session) {
      onSessionExpired?.()
      return
    }

    setCreating(true)
    setCreateError(null)
    try {
      await createFolder(session.token, newName.trim(), folderId)
      setNewName('')
      await load()
    } catch (err) {
      if (err.status === 401) {
        clearSession()
        onSessionExpired?.()
      } else {
        setCreateError(err.message)
      }
    } finally {
      setCreating(false)
    }
  }

  function startRename(folder) {
    setRenamingId(folder.id)
    setRenameValue(folder.name)
    setRenameError(null)
  }

  function cancelRename() {
    setRenamingId(null)
    setRenameError(null)
  }

  async function handleRename(event) {
    event.preventDefault()

    const problem = validateFolderName(renameValue)
    if (problem) {
      setRenameError(problem)
      return
    }

    const session = getSession()
    if (!session) {
      onSessionExpired?.()
      return
    }

    setRenaming(true)
    setRenameError(null)
    try {
      await renameFolder(session.token, renamingId, renameValue.trim())
      setRenamingId(null)
      await load()
    } catch (err) {
      if (err.status === 401) {
        clearSession()
        onSessionExpired?.()
      } else {
        setRenameError(err.message)
      }
    } finally {
      setRenaming(false)
    }
  }

  const current = content?.folder
  const backHref = current?.parentId ? `/files?folder=${encodeURIComponent(current.parentId)}` : '/files'

  return (
    <section>
      {(current || loadError) && (
        <a className="back-link" href={current ? backHref : '/files'}>
          &larr; {current ? 'Back' : 'Back to my files'}
        </a>
      )}

      <div className="section-header">
        <h2 className="folder-title">{current ? current.name : 'My files'}</h2>
        <button className="btn secondary" onClick={load} disabled={loading}>
          Refresh
        </button>
      </div>

      {loadError && (
        <p className="error" role="alert">
          {loadError}
        </p>
      )}

      {content && (
        <form className="folder-form" onSubmit={handleCreate} noValidate>
          <div className="field">
            <input
              aria-label="New folder name"
              placeholder="New folder name"
              value={newName}
              onChange={(e) => setNewName(e.target.value)}
              aria-invalid={createError ? 'true' : undefined}
            />
            {createError && (
              <p className="field-error" role="alert">
                {createError}
              </p>
            )}
          </div>
          <button className="btn primary" type="submit" disabled={creating}>
            {creating && <span className="spinner" aria-hidden="true" />}
            Create folder
          </button>
        </form>
      )}

      {loading && !content && <p className="muted">Loading folders...</p>}

      {content && content.folders.length === 0 && (
        <p className="empty">This folder has no subfolders yet.</p>
      )}

      {content && content.folders.length > 0 && (
        <ul className="folder-list">
          {content.folders.map((folder) => (
            <li key={folder.id} className="folder-item">
              {renamingId === folder.id ? (
                <form className="folder-rename" onSubmit={handleRename} noValidate>
                  <input
                    aria-label={`New name for ${folder.name}`}
                    value={renameValue}
                    onChange={(e) => setRenameValue(e.target.value)}
                    onKeyDown={(e) => e.key === 'Escape' && cancelRename()}
                    aria-invalid={renameError ? 'true' : undefined}
                    autoFocus
                  />
                  <button className="btn primary" type="submit" disabled={renaming}>
                    Save
                  </button>
                  <button className="btn secondary" type="button" onClick={cancelRename}>
                    Cancel
                  </button>
                  {renameError && (
                    <p className="field-error" role="alert">
                      {renameError}
                    </p>
                  )}
                </form>
              ) : (
                <>
                  <a className="folder-name" href={`/files?folder=${encodeURIComponent(folder.id)}`}>
                    {folder.name}
                  </a>
                  <time className="folder-meta" dateTime={folder.updatedAt}>
                    {new Date(folder.updatedAt).toLocaleDateString()}
                  </time>
                  <button type="button" className="link-button" onClick={() => startRename(folder)}>
                    Rename
                  </button>
                </>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}