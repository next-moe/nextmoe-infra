import { classifyWorkLink } from './externalLinks'

export interface WorkRef {
  source: string
  external_id: string
}

const DLSITE_NUMBER = /^(?:RJ|VJ|BJ)\d{5,10}$/i
const VNDB_NUMBER = /^v\d+$/i
const HOST_AND_PATH = /^(?:[a-z0-9-]+\.)+[a-z]+\//i

const EXTERNAL_IDS: Record<string, (id: string) => string | null> = {
  vndb: (id) =>
    VNDB_NUMBER.test(id)
      ? id.toLowerCase()
      : /^\d+$/.test(id)
        ? `v${id}`
        : null,
  bangumi: (id) => (/^\d+$/.test(id) ? id : null),
  steam: (id) => (/^\d+$/.test(id) ? id : null),
  dlsite: (id) => (DLSITE_NUMBER.test(id) ? id.toUpperCase() : null)
}

const workRef = (source: string, id: string): WorkRef | null => {
  const externalId = EXTERNAL_IDS[source.toLowerCase()]?.(id)
  return externalId
    ? { source: source.toLowerCase(), external_id: externalId }
    : null
}

const parseEntry = (entry: string): WorkRef | null => {
  if (DLSITE_NUMBER.test(entry)) {
    return workRef('dlsite', entry)
  }
  if (VNDB_NUMBER.test(entry)) {
    return workRef('vndb', entry)
  }
  const url = HOST_AND_PATH.test(entry) ? `https://${entry}` : entry
  if (/^https?:\/\//i.test(url)) {
    const link = classifyWorkLink(url)
    return link && workRef(link.source, link.externalId)
  }
  const [source = '', id = ''] = entry.split(':')
  return workRef(source, id)
}

export interface ParsedWorkRefs {
  refs: WorkRef[]
  unknown: string[]
}

export const parseWorkRefs = (raw: string): ParsedWorkRefs => {
  const refs = new Map<string, WorkRef>()
  const unknown: string[] = []
  for (const entry of raw.split(/[\s,，、;；]+/).filter(Boolean)) {
    const ref = parseEntry(entry)
    if (ref) {
      refs.set(workRefKey(ref), ref)
    } else {
      unknown.push(entry)
    }
  }
  return { refs: [...refs.values()], unknown }
}

export const workRefKey = (ref: WorkRef) => `${ref.source}:${ref.external_id}`

export const isWorkNumber = (text: string) =>
  DLSITE_NUMBER.test(text) || VNDB_NUMBER.test(text)
