import { formatSize } from './fileRules'

export default function StorageUsage({ usage }) {
  if (!usage) return null

  return (
    <div className="storage-usage">
      <label htmlFor="storage-usage">
        {formatSize(usage.usedBytes)} of {formatSize(usage.quotaBytes)} used
      </label>
      <progress id="storage-usage" value={usage.usedBytes} max={usage.quotaBytes} />
    </div>
  )
}