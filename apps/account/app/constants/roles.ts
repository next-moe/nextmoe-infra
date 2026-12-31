export const ROLE_COLOR: Record<
  string,
  'primary' | 'success' | 'warning' | 'secondary' | 'default'
> = {
  ren: 'secondary',
  admin: 'primary',
  moderator: 'warning',
  creator: 'success',
  user: 'default',
}

export const roleColor = (role: string) => ROLE_COLOR[role] ?? 'default'

export const roleLabel = (role: string) =>
  role in ROLE_COLOR ? `role.${role}` : role

const ROLE_PRIORITY = ['ren', 'admin', 'moderator', 'creator']
export const primaryRole = (roles: string[] = []) =>
  ROLE_PRIORITY.find((r) => roles.includes(r)) ?? ''

export const STEP_UP_ROLES = ['admin', 'ren']
export const needsStepUp = (roles: string[] = []) =>
  roles.some((r) => STEP_UP_ROLES.includes(r))
