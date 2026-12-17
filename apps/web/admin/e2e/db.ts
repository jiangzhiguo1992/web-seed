import fs from 'node:fs'
import path from 'node:path'
import { Client, types } from 'pg'
import { parse } from 'yaml'

import { repoRoot, type DBExpect } from './manifest'

// timestamp(6) 不带时区：按 UTC 解析，避免宿主机时区偏移。
types.setTypeParser(1114, value => new Date(`${value.replace(' ', 'T')}Z`))

export interface Diff {
  added: Record<string, Array<Record<string, unknown>>>
  changed: Record<string, Array<{ key: Record<string, unknown>; set: Record<string, unknown> }>>
  removed: Record<string, Array<Record<string, unknown>>>
}

// PageDB 串行使用：reset 会 DROP SCHEMA public，不能并行跑多个场景。
export class PageDB {
  private client: Client
  private tableName: Record<string, string>
  private schemaSQL: string

  constructor(connectionString: string) {
    if (process.env.ACCEPTANCE_ALLOW_DESTRUCTIVE !== '1') {
      const name = new URL(connectionString).pathname.replace(/^\//, '')
      if (!name.includes('acceptance') && !name.includes('test')) {
        throw new Error(`refusing to reset database ${name}; set ACCEPTANCE_ALLOW_DESTRUCTIVE=1 to override`)
      }
    }
    this.client = new Client({ connectionString })
    this.tableName = loadTableNames()
    this.schemaSQL = fs.readFileSync(path.join(repoRoot, 'apps/api/schema.sql'), 'utf8')
  }

  async connect(): Promise<void> {
    await this.client.connect()
    await this.client.query("SET statement_timeout = '60s'")
  }

  async close(): Promise<void> {
    await this.client.end()
  }

  allTables(): string[] {
    return Object.keys(this.tableName).sort()
  }

  async reset(clock: string): Promise<void> {
    if (clock && !/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$/.test(clock)) {
      throw new Error(`invalid acceptance clock ${clock}`)
    }
    await this.client.query('DROP SCHEMA IF EXISTS public CASCADE')
    await this.client.query('CREATE SCHEMA public')
    const schema = clock ? this.schemaSQL.replaceAll('DEFAULT (now())', `DEFAULT ('${clock}'::timestamp)`) : this.schemaSQL
    for (const stmt of splitStatements(schema)) {
      await this.client.query(stmt)
    }
  }

  async seed(rows: Record<string, Array<Record<string, unknown>>>): Promise<void> {
    for (const [tableID, items] of Object.entries(rows)) {
      if (!items.length) continue
      const table = this.tableName[tableID]
      if (!table) throw new Error(`unknown table ${tableID}`)
      for (const row of items) {
        const columns = Object.keys(row).sort()
        const values = columns.map(column => encodeValue(row[column]))
        const placeholders = columns.map((_, i) => `$${i + 1}`)
        const sql = `INSERT INTO "${table}" (${columns.map(c => `"${c}"`).join(', ')}) VALUES (${placeholders.join(', ')})`
        await this.client.query(sql, values)
      }
    }
  }

  async snapshot(tables: string[]): Promise<Record<string, Array<Record<string, unknown>>>> {
    const out: Record<string, Array<Record<string, unknown>>> = {}
    for (const tableID of tables) {
      const table = this.tableName[tableID]
      if (!table) throw new Error(`unknown table ${tableID}`)
      const result = await this.client.query(`SELECT * FROM "${table}" ORDER BY "id"`)
      const integerColumns = new Set(
        result.fields.filter(field => [20, 21, 23].includes(field.dataTypeID)).map(field => field.name),
      )
      out[tableID] = result.rows.map((row: Record<string, unknown>) => normalizeRow(row, integerColumns))
    }
    return out
  }

  async diff(before: Record<string, Array<Record<string, unknown>>>, after: Record<string, Array<Record<string, unknown>>>): Promise<Diff> {
    const out: Diff = { added: {}, changed: {}, removed: {} }
    const tables = new Set([...Object.keys(before), ...Object.keys(after)])
    for (const table of tables) {
      const b = byKey(before[table] ?? [])
      const a = byKey(after[table] ?? [])
      for (const [key, row] of a) {
        const old = b.get(key)
        if (!old) {
          ;(out.added[table] ??= []).push(row)
          continue
        }
        const set: Record<string, unknown> = {}
        for (const [column, value] of Object.entries(row)) {
          if (column === 'id') continue
          if (stable(value) !== stable(old[column])) {
            set[column] = value
          }
        }
        if (Object.keys(set).length) {
          ;(out.changed[table] ??= []).push({ key: parseKey(row), set })
        }
      }
      for (const [key, row] of b) {
        if (!a.has(key)) {
          ;(out.removed[table] ??= []).push(row)
        }
      }
    }
    return out
  }

  assertDB(diff: Diff, want: DBExpect): string[] {
    const errors: string[] = []
    diff = filterDiff(diff, want.ignore_columns ?? {})
    want = filterExpected(want)
    if (want.unchanged !== 'strict') {
      errors.push('then.db.unchanged must be strict')
    }
    if (stable(canonicalRows(diff.added)) !== stable(canonicalRows(want.added ?? {}))) {
      errors.push(`db.added mismatch: got ${JSON.stringify(diff.added)}, want ${JSON.stringify(want.added)}`)
    }
    if (stable(removedKeys(diff.removed)) !== stable(removedKeys(want.removed ?? {}))) {
      errors.push(`db.removed mismatch: got ${JSON.stringify(diff.removed)}, want ${JSON.stringify(want.removed)}`)
    }
    if (stable(canonicalChanged(diff.changed)) !== stable(canonicalChanged(expectChanged(want.changed ?? {})))) {
      errors.push(`db.changed mismatch: got ${JSON.stringify(diff.changed)}, want ${JSON.stringify(want.changed)}`)
    }
    return errors
  }
}

function splitStatements(sql: string): string[] {
  const body = sql
    .split('\n')
    .filter(line => !line.trimStart().startsWith('--'))
    .join('\n')
  return body
    .split(';')
    .map(stmt => stmt.trim())
    .filter(Boolean)
}

function loadTableNames(): Record<string, string> {
  const dir = path.join(repoRoot, 'contracts/data/tables')
  const out: Record<string, string> = {}
  for (const file of fs.readdirSync(dir)) {
    if (!file.endsWith('.yaml')) continue
    const doc = parse(fs.readFileSync(path.join(dir, file), 'utf8')) as { id?: string; table?: { name?: string } }
    if (doc.id && doc.table?.name) {
      out[doc.id] = doc.table.name
    }
  }
  const storageFile = path.join(repoRoot, 'contracts/data/storage.yaml')
  const storage = parse(fs.readFileSync(storageFile, 'utf8')) as {
    tables?: Record<string, Record<string, Record<string, { table?: string }>>>
  }
  const storageOut: Record<string, string> = {}
  for (const [engine, databases] of Object.entries(storage.tables ?? {})) {
    for (const [database, entries] of Object.entries(databases)) {
      for (const [name, entry] of Object.entries(entries)) {
        if (entry.table && out[entry.table]) {
          storageOut[`data.storage.tables.${engine}.${database}.${name}`] = out[entry.table]
        }
      }
    }
  }
  // 页面场景统一使用 storage ID；只有没有 storage 映射时才回退到 table ID。
  return Object.keys(storageOut).length > 0 ? storageOut : out
}

function encodeValue(value: unknown): unknown {
  if (value && typeof value === 'object' && !(value instanceof Date)) {
    return JSON.stringify(value)
  }
  return value
}

function normalizeRow(row: Record<string, unknown>, integerColumns: Set<string>): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  for (const [key, value] of Object.entries(row)) {
    if (integerColumns.has(key) && typeof value === 'string') {
      out[key] = Number(value)
      continue
    }
    out[key] = normalizeValue(value)
  }
  return out
}

function normalizeValue(value: unknown): unknown {
  if (value instanceof Date) {
    return value.toISOString().replace('.000Z', 'Z')
  }
  if (Buffer.isBuffer(value)) {
    return value.toString('utf8')
  }
  if (Array.isArray(value)) {
    return value.map(normalizeValue)
  }
  if (value && typeof value === 'object') {
    const out: Record<string, unknown> = {}
    for (const [key, child] of Object.entries(value as Record<string, unknown>)) {
      out[key] = normalizeValue(child)
    }
    return out
  }
  return value
}

function filterDiff(diff: Diff, ignore: Record<string, string[]>): Diff {
  if (Object.keys(ignore).length === 0) {
    return diff
  }
  const out: Diff = { added: {}, changed: {}, removed: diff.removed }
  for (const [table, rows] of Object.entries(diff.added)) {
    const columns = new Set(ignore[table] ?? [])
    out.added[table] = rows.map(row => dropColumns(row, columns))
  }
  for (const [table, rows] of Object.entries(diff.changed)) {
    const columns = new Set(ignore[table] ?? [])
    for (const row of rows) {
      const set = dropColumns(row.set, columns)
      if (Object.keys(set).length === 0) continue
      ;(out.changed[table] ??= []).push({ key: row.key, set })
    }
  }
  return out
}

function filterExpected(want: DBExpect): DBExpect {
  if (!want.ignore_columns || Object.keys(want.ignore_columns).length === 0) {
    return want
  }
  const out: DBExpect = { ...want, added: {}, changed: {} }
  for (const [table, rows] of Object.entries(want.added)) {
    const columns = new Set(want.ignore_columns[table] ?? [])
    out.added[table] = rows.map(row => dropColumns(row, columns))
  }
  for (const [table, rows] of Object.entries(want.changed)) {
    const columns = new Set(want.ignore_columns[table] ?? [])
    out.changed[table] = rows.map(row => {
      const set = row.set && typeof row.set === 'object' ? dropColumns(row.set as Record<string, unknown>, columns) : {}
      return { ...row, set }
    })
  }
  return out
}

function dropColumns(row: Record<string, unknown>, columns: Set<string>): Record<string, unknown> {
  if (columns.size === 0) return row
  const out: Record<string, unknown> = {}
  for (const [key, value] of Object.entries(row)) {
    if (!columns.has(key)) out[key] = value
  }
  return out
}

function byKey(rows: Array<Record<string, unknown>>): Map<string, Record<string, unknown>> {
  return new Map(rows.map(row => [stable(parseKey(row)), row]))
}

function parseKey(row: Record<string, unknown>): Record<string, unknown> {
  if (row.key && typeof row.key === 'object') {
    return row.key as Record<string, unknown>
  }
  return { id: row.id }
}

function canonicalRows(rows: Record<string, Array<Record<string, unknown>>>): Record<string, string[]> {
  const out: Record<string, string[]> = {}
  for (const [table, items] of Object.entries(rows)) {
    out[table] = items.map(stable).sort()
  }
  return out
}

function removedKeys(rows: Record<string, Array<Record<string, unknown>>>): Record<string, string[]> {
  const out: Record<string, string[]> = {}
  for (const [table, items] of Object.entries(rows)) {
    out[table] = items.map(row => stable(parseKey(row))).sort()
  }
  return out
}

function expectChanged(rows: Record<string, Array<Record<string, unknown>>>): Record<string, Array<{ key: Record<string, unknown>; set: Record<string, unknown> }>> {
  const out: Record<string, Array<{ key: Record<string, unknown>; set: Record<string, unknown> }>> = {}
  for (const [table, items] of Object.entries(rows)) {
    out[table] = items.map(item => ({
      key: (item.key ?? {}) as Record<string, unknown>,
      set: (item.set ?? {}) as Record<string, unknown>,
    }))
  }
  return out
}

function canonicalChanged(rows: Record<string, Array<{ key: Record<string, unknown>; set: Record<string, unknown> }>>): Record<string, string[]> {
  const out: Record<string, string[]> = {}
  for (const [table, items] of Object.entries(rows)) {
    out[table] = items.map(item => stable({ key: item.key, set: item.set })).sort()
  }
  return out
}

function stable(value: unknown): string {
  if (value === null || value === undefined) return 'null'
  if (Array.isArray(value)) return `[${value.map(stable).join(',')}]`
  if (typeof value === 'object') {
    const obj = value as Record<string, unknown>
    return `{${Object.keys(obj).sort().map(key => `${JSON.stringify(key)}:${stable(obj[key])}`).join(',')}}`
  }
  return JSON.stringify(value)
}
