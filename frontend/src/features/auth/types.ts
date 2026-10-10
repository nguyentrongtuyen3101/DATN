// Khớp domain.RoleUser / RoleAdmin và handler.MeResponse của backend_core
export type Role = 'user' | 'admin'

export type CurrentUser = {
  id: string
  entraOid: string
  roles: Role[]
}
