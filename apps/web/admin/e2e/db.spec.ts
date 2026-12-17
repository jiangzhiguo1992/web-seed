import { expect, test } from '@playwright/test'

import { PageDB } from './db'

const databaseURL = process.env.ACCEPTANCE_DATABASE_URL ?? ''

test('page db reset/seed/snapshot/diff against real PostgreSQL', async () => {
  test.skip(!databaseURL, '需要 ACCEPTANCE_DATABASE_URL（一次性验收库）')
  const db = new PageDB(databaseURL)
  await db.connect()
  try {
    await db.reset('2026-01-01T00:00:00Z')
    await db.seed({
      'data.storage.tables.postgres.webseed.account': [
        {
          id: 1001,
          status: 1,
          number: 'DB-001',
          nickname: 'Alice',
          user_id: null,
          created_at: '2026-01-01T00:00:00Z',
          updated_at: '2026-01-01T00:00:00Z',
          deleted_at: null,
        },
      ],
    })
    const before = await db.snapshot(db.allTables())
    expect(before['data.storage.tables.postgres.webseed.account']).toHaveLength(1)
    expect(before['data.storage.tables.postgres.webseed.account'][0].number).toBe('DB-001')

    await db.seed({
      'data.storage.tables.postgres.webseed.account': [
        {
          id: 1002,
          status: 0,
          number: 'DB-002',
          nickname: 'Bob',
          user_id: null,
          created_at: '2026-01-01T00:00:00Z',
          updated_at: '2026-01-01T00:00:00Z',
          deleted_at: null,
        },
      ],
    })
    const after = await db.snapshot(db.allTables())
    const diff = await db.diff(before, after)
    expect(diff.added['data.storage.tables.postgres.webseed.account']).toHaveLength(1)
    expect(diff.added['data.storage.tables.postgres.webseed.account'][0].number).toBe('DB-002')
    expect(db.assertDB(diff, {
      added: {
        'data.storage.tables.postgres.webseed.account': [
          {
            id: 1002,
            status: 0,
            number: 'DB-002',
            nickname: 'Bob',
            user_id: null,
            created_at: '2026-01-01T00:00:00Z',
            updated_at: '2026-01-01T00:00:00Z',
            deleted_at: null,
          },
        ],
      },
      changed: {},
      removed: {},
      unchanged: 'strict',
    })).toEqual([])

    expect(db.assertDB(
      {
        added: { 'data.tables.verification_body': [{ id: 1, code_hash: 'random' }] },
        changed: { 'data.tables.verification_body': [{ key: { id: 1 }, set: { code_hash: 'rotated' } }] },
        removed: {},
      },
      {
        added: { 'data.tables.verification_body': [{ id: 1 }] },
        changed: {},
        removed: {},
        ignore_columns: { 'data.tables.verification_body': ['code_hash'] },
        unchanged: 'strict',
      },
    )).toEqual([])
  } finally {
    await db.close()
  }
})
