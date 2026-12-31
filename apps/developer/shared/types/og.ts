export interface DevOgKey {
  id: string
  brand: string
  created_at: string
}

export interface DevOgKeyMinted extends DevOgKey {
  key: string
}
