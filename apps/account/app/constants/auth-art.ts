export interface AuthArt {
  src: string
  headline: string
  caption?: string
}

/*
 * One illustration per auth surface, each chosen for what the page does: the
 * outstretched hand invites, the wave greets, the lantern is released, the
 * mirror shows the same person twice. Every pose faces the viewer's left, which
 * is why the art panel sits on the right — the figure leans toward the form.
 */
export const AUTH_ART = {
  login: {
    src: '/mascot/koi-login.webp',
    headline: 'art.login.headline',
    caption: 'art.login.caption'
  },
  register: {
    src: '/mascot/koi-register.webp',
    headline: 'art.register.headline',
    caption: 'art.register.caption'
  },
  authorize: {
    src: '/mascot/koi-authorize.webp',
    headline: 'art.authorize.headline',
    caption: 'art.authorize.caption'
  },
  forgot: {
    src: '/mascot/koi-forgot.webp',
    headline: 'art.forgot.headline',
    caption: 'art.forgot.caption'
  },
  reset: {
    src: '/mascot/koi-reset.webp',
    headline: 'art.reset.headline',
    caption: 'art.reset.caption'
  },
  federation: {
    src: '/mascot/koi-federation.webp',
    headline: 'art.federation.headline',
    caption: 'art.federation.caption'
  },
  farewell: {
    src: '/mascot/koi-farewell.webp',
    headline: 'art.farewell.headline',
    caption: 'art.farewell.caption'
  }
} satisfies Record<string, AuthArt>
