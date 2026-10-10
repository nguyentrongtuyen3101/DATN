import { LogIn, LogOut, UserRound } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { login, logout } from '@/lib/auth'

import { useCurrentUser } from '../hooks'

function initials(name: string) {
  const parts = name.trim().split(/\s+/).filter(Boolean)
  return (
    ((parts.at(-1)?.[0] ?? '') + (parts.length > 1 ? (parts[0][0] ?? '') : '')).toUpperCase() || '?'
  )
}

export function AccountMenu() {
  const { t } = useTranslation()
  const { isAuthenticated, displayName, email, hasRole } = useCurrentUser()

  if (!isAuthenticated) {
    return (
      <Button
        size="sm"
        onClick={() => void login()}
        aria-label={t('auth.login')}
        className="max-sm:size-8 max-sm:px-0"
      >
        <LogIn />
        <span className="max-sm:hidden">{t('auth.login')}</span>
      </Button>
    )
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" className="gap-2 px-2">
          <Avatar className="size-7">
            <AvatarFallback>{initials(displayName)}</AvatarFallback>
          </Avatar>
          <span className="hidden max-w-40 truncate sm:inline">{displayName}</span>
          {hasRole('admin') && <Badge>{t('auth.adminBadge')}</Badge>}
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-56">
        <DropdownMenuLabel className="font-normal">
          <p className="truncate font-medium">{displayName}</p>
          <p className="text-muted-foreground truncate text-xs">{email}</p>
        </DropdownMenuLabel>
        <DropdownMenuSeparator />
        <DropdownMenuItem asChild>
          <Link to="/account">
            <UserRound />
            {t('auth.account')}
          </Link>
        </DropdownMenuItem>
        <DropdownMenuItem onSelect={() => void logout()}>
          <LogOut />
          {t('auth.logout')}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
