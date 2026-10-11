import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar'
import { cn } from '@/lib/utils'

import { avatarUrl, initials } from '../avatar'
import { useGravatar } from '../hooks'

/**
 * Ảnh đại diện: avatar mặc định đã chọn (lưu trên Entra) -> Gravatar theo email -> chữ cái đầu của tên.
 * Ảnh nào tải lỗi thì Avatar tự hiện phần dự phòng.
 */
export function UserAvatar({
  name,
  email,
  avatarId,
  size = 64,
  className,
  fallbackClassName,
}: {
  name: string
  email?: string
  avatarId?: string
  /** Kích thước ảnh Gravatar cần tải (px) */
  size?: number
  className?: string
  fallbackClassName?: string
}) {
  const gravatar = useGravatar(avatarId ? undefined : email, size)
  const src = avatarId ? avatarUrl(avatarId) : gravatar

  return (
    <Avatar className={className}>
      {src && <AvatarImage key={src} src={src} alt={name} />}
      <AvatarFallback className={cn(fallbackClassName)}>{initials(name)}</AvatarFallback>
    </Avatar>
  )
}
