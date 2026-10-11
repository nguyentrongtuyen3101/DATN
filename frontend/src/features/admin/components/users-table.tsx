import { useTranslation } from 'react-i18next'

import { EmptyState, ErrorState, LoadingState } from '@/components/page-state'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { useCurrentUser, type Role } from '@/features/auth'
import { UserAvatar } from '@/features/profile'

import { useAdminUsers, useSetUserRole } from '../hooks'

const ROLES: Role[] = ['user', 'admin']

/**
 * Người dùng + role. Tên / email tra trực tiếp trên Entra (Microsoft Graph, backend không lưu); oid hiện khi rê
 * chuột vào tên. "Thu" role chỉ gỡ quyền trong hệ thống, không xoá tài khoản trên Entra.
 */
export function UsersTable() {
  const { t } = useTranslation()
  const { user: me } = useCurrentUser()
  const users = useAdminUsers()
  const setRole = useSetUserRole()

  if (users.isPending) return <LoadingState />
  if (users.error) return <ErrorState error={users.error} />
  const { users: list, directoryConfigured, directoryError } = users.data
  if (list.length === 0) return <EmptyState>{t('admin.users.empty')}</EmptyState>

  return (
    <div className="space-y-3">
      <p className="text-muted-foreground text-sm">{t('admin.users.note')}</p>
      {!directoryConfigured && (
        <Alert>
          <AlertDescription>{t('admin.users.directoryOff')}</AlertDescription>
        </Alert>
      )}
      {directoryError && (
        <Alert variant="destructive">
          <AlertDescription>
            {t('admin.users.directoryError', { error: directoryError })}
          </AlertDescription>
        </Alert>
      )}
      {setRole.error && <p className="text-destructive text-sm">{setRole.error.message}</p>}
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t('admin.users.name')}</TableHead>
            <TableHead>{t('admin.users.roles')}</TableHead>
            <TableHead className="text-right">{t('admin.users.watchlist')}</TableHead>
            <TableHead className="text-right">{t('admin.users.actions')}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {list.map((u) => {
            const isMe = u.id === me?.id
            return (
              <TableRow key={u.id}>
                <TableCell title={`${t('admin.users.entraOid')}: ${u.entraOid}`}>
                  <div className="flex items-center gap-2">
                    <UserAvatar
                      name={u.displayName || '?'}
                      email={u.email}
                      avatarId={u.avatarId}
                      size={56}
                      className="size-7"
                      fallbackClassName="text-xs"
                    />
                    {u.displayName ? (
                      <span className="font-medium">{u.displayName}</span>
                    ) : (
                      <span className="text-muted-foreground italic">
                        {t('admin.users.noName')}
                      </span>
                    )}
                    {isMe && <Badge variant="outline">{t('admin.users.you')}</Badge>}
                  </div>
                  {u.email && <p className="text-muted-foreground text-xs">{u.email}</p>}
                </TableCell>
                <TableCell>
                  <div className="flex gap-1.5">
                    {u.roles.length === 0 ? (
                      <span className="text-muted-foreground text-xs">
                        {t('admin.users.noRole')}
                      </span>
                    ) : (
                      u.roles.map((r) => (
                        <Badge key={r} variant={r === 'admin' ? 'default' : 'secondary'}>
                          {t(`account.role.${r}`)}
                        </Badge>
                      ))
                    )}
                  </div>
                </TableCell>
                <TableCell className="text-right tabular-nums">{u.watchlistItems}</TableCell>
                <TableCell>
                  <div className="flex justify-end gap-2">
                    {ROLES.map((role) => {
                      const has = u.roles.includes(role)
                      // Không cho tự thu quyền admin của chính mình (backend cũng chặn)
                      const locked = isMe && role === 'admin' && has
                      return (
                        <Button
                          key={role}
                          size="sm"
                          variant={has ? 'outline' : 'secondary'}
                          disabled={locked || setRole.isPending}
                          title={locked ? t('admin.users.selfLock') : undefined}
                          onClick={() => setRole.mutate({ userId: u.id, role, enabled: !has })}
                        >
                          {t(has ? 'admin.users.revoke' : 'admin.users.grant', {
                            role: t(`account.role.${role}`),
                          })}
                        </Button>
                      )
                    })}
                  </div>
                </TableCell>
              </TableRow>
            )
          })}
        </TableBody>
      </Table>
    </div>
  )
}
