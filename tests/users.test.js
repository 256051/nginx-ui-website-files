import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { candidates, readAdmins, sameAccount } from '../src/users.js'

const account = (id, name, props) => ({ id, name, status: true, role: 'admin', ...props })
const first = { user_id: '1', username: 'First' }
const other = { user_id: '6', username: 'Other' }

test('only read paginated /users and keep eligible IDs and names', async () => {
  const pages = [
    [
      account(1, 'First', { email: 'ignored@example.org' }),
      account(2, 'disabled', { status: false }),
      account(3, 'reader', { role: 'read_only' }),
      account(4, 'removed', { deleted_at: '2026-01-01' }),
      account(5, 'unknown', { role: null }),
    ],
    [
      account(6, 'Other'),
      account(0, 'invalid'),
      account(7, '  '),
      account(8, 'not-enabled', { status: 1 }),
    ],
  ]
  const calls = []
  const rows = await readAdmins({
    async get(path, config) {
      calls.push([path, config])
      const page = calls.length
      return {
        data: pages[page - 1],
        pagination: { current_page: page, total_pages: pages.length },
      }
    },
  })
  assert.deepEqual(
    calls,
    [1, 2].map((page) => ['/users', { params: { page, page_size: 100 } }]),
  )
  assert.deepEqual(rows, [first, other])
})

test('exclude already bound IDs or names and keep the edited user available', () => {
  const rows = [first, other]
  assert.deepEqual(candidates(rows, [first], -1, ' TH '), [other])
  assert.deepEqual(candidates(rows, [first], 0, 'fir'), [first])
  assert.deepEqual(candidates(rows, [first, other], -1, ''), [])
  assert.deepEqual(candidates(rows, [{ user_id: '1', username: 'Other' }], -1, ''), [])
  assert(!sameAccount(first, { ...first, username: 'renamed' }))
  assert(!sameAccount(first, { ...first, user_id: '23' }))
})

test('deny incomplete or unavailable lists, including a repeated page', async () => {
  await assert.rejects(
    readAdmins({
      get: async () => {
        throw Error('403')
      },
    }),
  )
  await assert.rejects(readAdmins({ get: async () => ({ data: [] }) }))
  await assert.rejects(
    readAdmins({
      get: async () => ({
        data: [account(1, 'user')],
        pagination: { current_page: 1, total_pages: 2 },
      }),
    }),
  )
})

test('only request the user and site picker permissions', () => {
  const manifest = JSON.parse(readFileSync(new URL('../plugin.json', import.meta.url)))
  assert.deepEqual(manifest.permissions, ['core_api', 'sites.read', 'nginx.config.read'])
})
