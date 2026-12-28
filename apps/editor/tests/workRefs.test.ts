import { describe, expect, it } from 'vitest'
import { existingWorks } from '../app/utils/creation'
import { isWorkNumber, parseWorkRefs, workRefKey } from '../app/utils/workRefs'

const keys = (raw: string) => parseWorkRefs(raw).refs.map(workRefKey)

describe('source links of a new work', () => {
  it('reads the address of a page', () => {
    expect(
      keys('https://www.dlsite.com/maniax/work/=/product_id/RJ162718.html')
    ).toEqual(['dlsite:RJ162718'])
    expect(
      keys(
        'https://www.dlsite.com/maniax/work/=/product_id/rj01234567.html/?locale=zh_CN'
      )
    ).toEqual(['dlsite:RJ01234567'])
    expect(
      keys(
        'https://vndb.org/v17 https://bgm.tv/subject/12345\nhttps://store.steampowered.com/app/412830/STEINSGATE/'
      )
    ).toEqual(['vndb:v17', 'bangumi:12345', 'steam:412830'])
    expect(keys('vndb.org/v17，bangumi.tv/subject/9')).toEqual([
      'vndb:v17',
      'bangumi:9'
    ])
  })

  it('reads a number on its own and with its source', () => {
    expect(keys('RJ162718 v17')).toEqual(['dlsite:RJ162718', 'vndb:v17'])
    expect(keys('vndb:v17, Bangumi:123、dlsite:rj162718')).toEqual([
      'vndb:v17',
      'bangumi:123',
      'dlsite:RJ162718'
    ])
    expect(keys('vndb:17')).toEqual(['vndb:v17'])
  })

  it('counts the same work once', () => {
    expect(keys('v17 vndb:V17 https://vndb.org/v17#main')).toEqual(['vndb:v17'])
  })

  it('names what it cannot use instead of dropping it', () => {
    const { refs, unknown } = parseWorkRefs(
      'v17 junk https://example.com/game twitter:someone https://vndb.org/p24 dlsite:12'
    )
    expect(refs.map(workRefKey)).toEqual(['vndb:v17'])
    expect(unknown).toEqual([
      'junk',
      'https://example.com/game',
      'twitter:someone',
      'https://vndb.org/p24',
      'dlsite:12'
    ])
    expect(parseWorkRefs('  ')).toEqual({ refs: [], unknown: [] })
  })

  it('knows a number that search can look up', () => {
    expect(['RJ162718', 'vj015443', 'v17'].every(isWorkNumber)).toBe(true)
    expect(['v', 'RJ1', 'Vampire', '17'].some(isWorkNumber)).toBe(false)
  })

  it('finds the work that a refused creation names', () => {
    const suspects = [{ id: '4598', display_name: 'Teaching Feeling' }]
    expect(
      existingWorks({ data: { code: 'ALREADY_EXISTS', suspects } })
    ).toEqual(suspects)
    expect(existingWorks({ data: { code: 'ALREADY_EXISTS' } })).toBeNull()
    expect(
      existingWorks({ data: { code: 'DUPLICATE_SUSPECTS', suspects } })
    ).toBeNull()
  })
})
