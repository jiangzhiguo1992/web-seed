export interface AccountDeletedPayload {
  id: number
}

export interface AdminTopics {
  accountDeleted: AccountDeletedPayload
}

type PayloadOf<K extends keyof AdminTopics> = AdminTopics[K]
type Listener = (payload: never) => void

const listeners = new Map<keyof AdminTopics, Set<Listener>>()

export function subscribe<K extends keyof AdminTopics>(
  topic: K,
  listener: (payload: PayloadOf<K>) => void,
): () => void {
  const set = listeners.get(topic) ?? new Set<Listener>()
  set.add(listener as Listener)
  listeners.set(topic, set)
  return () => {
    set.delete(listener as Listener)
    if (set.size === 0) listeners.delete(topic)
  }
}

export function publish<K extends keyof AdminTopics>(topic: K, payload: PayloadOf<K>): void {
  for (const listener of listeners.get(topic) ?? []) {
    ;(listener as (value: PayloadOf<K>) => void)(payload)
  }
}
