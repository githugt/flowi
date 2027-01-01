// An authentication another screen asks to see: the Authentications screen opens its card and forgets the request.
export const wantedAuth = $state<{ current: { collection: string; name: string } | null }>({ current: null })
