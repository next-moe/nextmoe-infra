export interface ConsentClaim {
  key: 'picture' | 'name' | 'email' | 'sub' | 'roles' | 'content'
  field: string
  scope?: string
}

/*
 * The consent screen states this list is exactly what /oauth/userinfo hands
 * over, so it has to follow dto.UserInfoResponse rather than the scope names:
 * id, sub, roles and site_roles are filled on every request whatever the scope
 * was, and only name/picture (profile) and email (email) are actually gated.
 * A list keyed purely on scopes would have understated what a client holding
 * nothing but openid receives.
 */
export const CONSENT_CLAIMS: ConsentClaim[] = [
  { key: 'picture', field: 'picture', scope: 'profile' },
  { key: 'name', field: 'name', scope: 'profile' },
  { key: 'email', field: 'email', scope: 'email' },
  {
    key: 'content',
    field: 'adult_confirmed · nsfw_display',
    scope: 'profile'
  },
  { key: 'sub', field: 'sub · id' },
  { key: 'roles', field: 'roles · site_roles' }
]

export const IDENTITY_SCOPES = ['openid', 'profile', 'email']
