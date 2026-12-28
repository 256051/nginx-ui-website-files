// Keep the host client here. Components receive a parameterless reader, never
// the host client or the raw account objects.
export async function readAdmins(client) {
  const result = new Map()
  let pages
  for (let page = 1; ; page++) {
    const { data, pagination } = await client.get('/users', {
      params: { page, page_size: 100 },
    })
    pages ??= pagination?.total_pages
    if (
      !Array.isArray(data) ||
      !Number.isSafeInteger(pages) ||
      pages < 0 ||
      pagination?.current_page !== page ||
      pagination.total_pages !== pages ||
      (data.length === 0 && page < pages)
    )
      throw Error('用户列表发生变化或分页无效')
    for (const account of data) {
      if (account?.role !== 'admin' || account.status !== true || account.deleted_at) continue
      const { id, name } = account
      if (
        !Number.isSafeInteger(id) ||
        id < 1 ||
        typeof name !== 'string' ||
        !name ||
        name.trim() !== name
      )
        continue
      if (result.has(id)) throw Error('用户列表发生变化')
      result.set(id, { user_id: String(id), username: name })
    }
    if (page >= pages)
      return [...result.values()].sort((a, b) => a.username.localeCompare(b.username))
  }
}

export function candidates(accounts, users, index, search) {
  const term = search.trim().toLowerCase()
  return accounts.filter(
    (a) =>
      a.username.toLowerCase().includes(term) &&
      !users.some((u, i) => i !== index && (u.user_id === a.user_id || u.username === a.username)),
  )
}

export function sameAccount(a, b) {
  return a.user_id === b.user_id && a.username === b.username
}
