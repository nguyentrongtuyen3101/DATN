/** Ảnh của avatar mặc định (file tĩnh trong frontend/public/avatars). */
export const avatarUrl = (id: string) => `/avatars/${id}.png`

export function initials(name: string) {
  const parts = name.trim().split(/\s+/).filter(Boolean)
  return (
    ((parts.at(-1)?.[0] ?? '') + (parts.length > 1 ? (parts[0][0] ?? '') : '')).toUpperCase() || '?'
  )
}
