import { useCallback, useEffect, useRef, useState } from 'react'
import {
  createFolder,
  deleteFile,
  deleteFolder,
  fetchFolderContent,
  renameFile,
  renameFolder,
  uploadFile,
  downloadFile,
  fetchStorageUsage,
  replaceFileContent,
} from './api'
import { ALLOWED_EXTENSIONS, MAX_FILE_SIZE, formatSize, validateFile, validateFileRename } from './fileRules'
import { validateFolderName } from './folderRules'
import { clearSession, getSession } from './session'
import StorageUsage from './StorageUsage'

function currentFolderId() {
  return new URLSearchParams(window.location.search).get('folder') ?? ''
}

function formatDateTime(value) {
  return new Date(value).toLocaleString(undefined, { dateStyle: 'short', timeStyle: 'short' })
}

export default function FoldersPage({ onSessionExpired }) {
  const folderId = currentFolderId()
  const fileInput = useRef(null)

  const [content, setContent] = useState(null)
  const [usage, setUsage] = useState(null)
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState(null)

  const [newName, setNewName] = useState('')
  const [createError, setCreateError] = useState(null)
  const [creating, setCreating] = useState(false)

  const [uploadError, setUploadError] = useState(null)
  const [uploading, setUploading] = useState(false)

  const [renamingId, setRenamingId] = useState(null)
  const [renameValue, setRenameValue] = useState('')
  const [renameError, setRenameError] = useState(null)
  const [renaming, setRenaming] = useState(false)

  const [downloadError, setDownloadError] = useState(null)

  const [deleteError, setDeleteError] = useState(null)

  const load = useCallback(async () => {
    setLoading(true)
    setLoadError(null)
    setDownloadError(null)

    const session = getSession()
    if (!session) {
      setLoading(false)
      onSessionExpired?.()
      return
    }

    try {
      const data = await fetchFolderContent(session.token, folderId)
      setContent({
        folder: data.folder ?? null,
        folders: data.folders ?? [],
        files: data.files ?? [],
      })
      fetchStorageUsage(session.token).then(setUsage, () => setUsage(null))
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

  async function handleUpload(event) {
    event.preventDefault()

    const file = fileInput.current?.files?.[0]
    const problem = validateFile(file)
    if (problem) {
      setUploadError(problem)
      return
    }

    const session = getSession()
    if (!session) {
      onSessionExpired?.()
      return
    }

    setUploading(true)
    setUploadError(null)
    try {
      const existing = content.files.find((f) => f.name === file.name.trim())
      if (existing) {
        if (!window.confirm(`"${existing.name}" already exists. Replace it with this version?`)) return
        await replaceFileContent(session.token, existing.id, file)
      } else {
        await uploadFile(session.token, file, folderId)
      }
      fileInput.current.value = ''
      await load()
    } catch (err) {
      if (err.status === 401) {
        clearSession()
        onSessionExpired?.()
      } else {
        setUploadError(err.message)
      }
    } finally {
      setUploading(false)
    }
  }

  async function handleDownload(file) {
    const session = getSession()
    if (!session) {
      onSessionExpired?.()
      return
    }

    setDownloadError(null)
    try {
      const blob = await downloadFile(session.token, file.id)
      const url = URL.createObjectURL(blob)
      const link = document.createElement('a')
      link.href = url
      link.download = file.name
      document.body.appendChild(link)
      link.click()
      link.remove()
      setTimeout(() => URL.revokeObjectURL(url), 0)
    } catch (err) {
      if (err.status === 401) {
        clearSession()
        onSessionExpired?.()
      } else {
        setDownloadError({ fileId: file.id, message: err.message })
      }
    }
  }

  async function handleDelete(file) {
    if (!window.confirm(`Delete "${file.name}"? This cannot be undone.`)) return

    const session = getSession()
    if (!session) {
      onSessionExpired?.()
      return
    }

    setDeleteError(null)
    try {
      await deleteFile(session.token, file.id)
      await load()
    } catch (err) {
      if (err.status === 401) {
        clearSession()
        onSessionExpired?.()
      } else {
        setDeleteError(err.message)
      }
    }
  }

  async function handleDeleteFolder(folder) {
    if (!window.confirm(`Delete "${folder.name}" and everything inside it? This cannot be undone.`)) return

    const session = getSession()
    if (!session) {
      onSessionExpired?.()
      return
    }

    setDeleteError(null)
    try {
      await deleteFolder(session.token, folder.id)
      await load()
    } catch (err) {
      if (err.status === 401) {
        clearSession()
        onSessionExpired?.()
      } else {
        setDeleteError(err.message)
        await load()
      }
    }
  }

  function startRename(item) {
    setRenamingId(item.id)
    setRenameValue(item.name)
    setRenameError(null)
  }

  function cancelRename() {
    setRenamingId(null)
    setRenameError(null)
  }

  async function handleRename(event) {
    event.preventDefault()

    const file = content.files.find((f) => f.id === renamingId)
    const problem = file ? validateFileRename(renameValue, file.contentType) : validateFolderName(renameValue)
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
      const rename = file ? renameFile : renameFolder
      await rename(session.token, renamingId, renameValue.trim())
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

  function renderRenameForm(name) {
    return (
      <form className="folder-rename" onSubmit={handleRename} noValidate>
        <input
          aria-label={`New name for ${name}`}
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
    )
  }

  const current = content?.folder
  const backHref = current?.parentId ? `/files?folder=${encodeURIComponent(current.parentId)}` : '/files'
  const isEmpty = content && content.folders.length === 0 && content.files.length === 0

  return (
    <section>
      {(current || loadError) && (
        <a className="back-link" href={current ? backHref : '/files'}>
          &larr; {current ? 'Back' : 'Back to my files'}
        </a>
      )}

      {loadError && (
        <p className="error" role="alert">
          {loadError}
        </p>
      )}

      <StorageUsage usage={usage} />
      {content && (
        <>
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

          <form className="folder-form" onSubmit={handleUpload} noValidate>
            <div className="field">
              <input
                ref={fileInput}
                type="file"
                aria-label="File to upload"
                accept={ALLOWED_EXTENSIONS.join(',')}
                aria-invalid={uploadError ? 'true' : undefined}
              />
              {uploadError && (
                <p className="field-error" role="alert">
                  {uploadError}
                </p>
              )}
              <p className="muted upload-hint">
                Allowed: {ALLOWED_EXTENSIONS.join(', ')} &middot; up to {formatSize(MAX_FILE_SIZE)}
              </p>
            </div>
            <button className="btn primary" type="submit" disabled={uploading}>
              {uploading && <span className="spinner" aria-hidden="true" />}
              Upload
            </button>
          </form>
        </>
      )}

      {loading && !content && <p className="muted">Loading...</p>}

      {isEmpty && <p className="empty">This folder is empty.</p>}

      {deleteError && (
        <p className="field-error" role="alert">
          {deleteError}
        </p>
      )}

      {content && content.folders.length > 0 && (
        <>
          <h3 className="list-heading">Folders</h3>
          <ul className="folder-list">
            {content.folders.map((folder) => (
              <li key={folder.id} className="folder-item">
                {renamingId === folder.id ? (
                  renderRenameForm(folder.name)
                ) : (
                  <>
                    <a className="folder-name" href={`/files?folder=${encodeURIComponent(folder.id)}`}>
                      {folder.name}
                    </a>
                    <span className="folder-meta">Folder</span>
                    <time className="folder-meta" dateTime={folder.updatedAt}>
                      {formatDateTime(folder.updatedAt)}
                    </time>
                    <button type="button" className="link-button" onClick={() => startRename(folder)}>
                      Rename
                    </button>
                    <button type="button" className="link-button" onClick={() => handleDeleteFolder(folder)}>
                      Delete
                    </button>
                  </>
                )}
              </li>
            ))}
          </ul>
        </>
      )}

      {content && content.files.length > 0 && (
        <>
          <h3 className="list-heading">Files</h3>
          <ul className="folder-list">
            {content.files.map((file) => (
              <li key={file.id} className={downloadError?.fileId === file.id ? 'folder-item with-error' : 'folder-item'}>
                {renamingId === file.id ? (
                  renderRenameForm(file.name)
                ) : (
                  <>
                    <span className="file-name" title={file.name}>
                      {file.name}
                    </span>
                    <span className="folder-meta">{file.name.split('.').pop().toUpperCase()}</span>
                    <span className="folder-meta">{formatSize(file.size)}</span>
                    <time className="folder-meta" dateTime={file.updatedAt}>
                      {formatDateTime(file.updatedAt)}
                    </time>
                    <button type="button" className="link-button" onClick={() => handleDownload(file)}>
                      Download
                    </button>
                    <button type="button" className="link-button" onClick={() => startRename(file)}>
                      Rename
                    </button>
                    <button type="button" className="link-button" onClick={() => handleDelete(file)}>
                      Delete
                    </button>
                    {downloadError?.fileId === file.id && (
                      <p className="field-error" role="alert">
                        {downloadError.message}
                      </p>
                    )}
                  </>
                )}
              </li>
            ))}
          </ul>
        </>
      )}
    </section>
  )
}