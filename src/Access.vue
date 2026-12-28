<script setup>
import { ref, computed, onMounted } from 'vue'
import { candidates, sameAccount } from './users.js'
const { api, listAdmins } = defineProps({ api: Object, listAdmins: Function })
const emit = defineEmits(['back'])
const info = ref(null),
  original = ref(''),
  tab = ref(0),
  busy = ref(false)
const error = ref(''),
  notice = ref(''),
  edit = ref(null),
  dialog = ref(null),
  invalid = ref('')
const value = () =>
  JSON.stringify({
    users: info.value.users,
    sites: info.value.sites,
    directories: info.value.directories,
  })
const dirty = computed(() => info.value && value() !== original.value)
const approved = computed(() => info.value.directories?.approved ?? info.value.policy.allowed_roots)
const hasFreeRoot = computed(() =>
  approved.value.some((root) => !info.value.sites.some((s) => s.root === root)),
)
const owner = (u) =>
  u.user_id === info.value.policy.user_id && u.username === info.value.policy.username
const time = (t) => new Date(t).toLocaleString('zh-CN', { hour12: false })
const tabs = ['管理员授权', '站点管理', '目录白名单', '变更与恢复']
const catalog = ref([]),
  scanError = ref(''),
  scanning = ref(false)
const directoryRows = computed(() => {
  const { sites, directories } = info.value
  const rows = new Map()
  for (const root of [
    ...approved.value,
    ...(directories?.rejected || []),
    ...catalog.value.map((s) => s.root),
  ]) {
    if (rows.has(root)) continue
    const used = sites.find((s) => s.root === root)
    const names = catalog.value.filter((s) => s.root === root).map((s) => s.domain)
    const locked = !!used || JSON.parse(original.value).sites.some((s) => s.root === root)
    const status = used
      ? '使用中'
      : locked
        ? '待解除'
        : approved.value.includes(root)
          ? '已批准'
          : directories?.rejected.includes(root)
            ? '已拒绝'
            : '待批准'
    rows.set(root, { root, status, locked, names: used ? [used.domain] : names })
  }
  return [...rows.values()].sort(
    (a, b) => Number(b.status === '待批准') - Number(a.status === '待批准'),
  )
})
async function scanDirectories() {
  if (!info.value?.directories || scanning.value) return
  scanning.value = true
  scanError.value = ''
  catalog.value = []
  try {
    const { data } = await api.get('/management/directories')
    catalog.value = data.sites
    if (data.skipped) scanError.value = '有 ' + data.skipped + ' 个站点无法读取，已跳过。'
  } catch {
    scanError.value = '站点列表读取失败，请检查插件的站点和配置读取权限。'
  } finally {
    scanning.value = false
  }
}
function selectTab(i) {
  tab.value = i
  if (i === 2) scanDirectories()
}
function decide(root, decision) {
  const rules = info.value.directories
  rules.approved = rules.approved.filter((x) => x !== root)
  rules.rejected = rules.rejected.filter((x) => x !== root)
  if (decision) rules[decision].push(root)
  error.value = ''
}
function approveAndAdd(root) {
  show('sites', -1, root)
}
const options = computed(() => {
  const e = edit.value
  return e?.kind === 'users' ? candidates(e.accounts, info.value.users, e.index, e.search) : []
})
const selection = computed(() => options.value.find((a) => a.user_id === edit.value.user_id))
const siteOptions = computed(() => {
  const e = edit.value
  if (e?.kind !== 'sites') return []
  const term = e.search.trim().toLowerCase()
  return e.choices.filter(
    (s) =>
      !info.value.sites.some(
        (other, i) => i !== e.index && (other.root === s.root || other.domain === s.domain),
      ) && [s.name, s.domain, s.root].some((text) => text.toLowerCase().includes(term)),
  )
})
const selectedSite = computed(() => siteOptions.value.find((s) => s === edit.value.choice))
async function refreshSites() {
  const draft = edit.value
  draft.loading = true
  draft.choices = []
  draft.choice = null
  draft.failed = false
  invalid.value = ''
  try {
    const { data } = await api.get(
      info.value.directories ? '/management/directories' : '/management/sites',
    )
    if (!Array.isArray(data?.sites)) throw Error()
    draft.choices = data.sites.filter((s) =>
      draft.approving ? s.root === draft.approving : approved.value.includes(s.root),
    )
    draft.skipped = data.skipped
    const previous = info.value.sites[draft.index]
    draft.choice = draft.choices.find(
      (s) => s.domain === previous?.domain && s.root === previous.root,
    )
    if (draft.approving && siteOptions.value.length === 1) draft.choice = siteOptions.value[0]
  } catch {
    draft.failed = true
  } finally {
    draft.loading = false
  }
}
const unavailable = '读取用户列表失败，请检查面板登录状态及 core_api 权限后重试。'
async function refreshAccounts() {
  const draft = edit.value
  draft.loading = true
  draft.failed = false
  draft.accounts = []
  invalid.value = ''
  try {
    draft.accounts = await listAdmins()
  } catch {
    draft.failed = true
  } finally {
    draft.loading = false
  }
}
function failure(e) {
  const msg = e.response?.data
  return typeof msg === 'string' && msg.length < 240
    ? msg.trim()
    : msg?.message || e.message || '操作失败'
}
async function load(note = '') {
  busy.value = true
  error.value = ''
  notice.value = note
  try {
    const { data } = await api.get('/management')
    if (!data?.policy || !Array.isArray(data.users)) throw Error('授权配置不可用')
    info.value = data
    original.value = value()
    if (tab.value === 2) await scanDirectories()
  } catch (e) {
    info.value = null
    error.value = failure(e)
  } finally {
    busy.value = false
  }
}
onMounted(() => load())
function discard() {
  return !dirty.value || window.confirm('放弃尚未保存的授权更改？')
}
function back() {
  if (discard()) emit('back')
}
function show(kind, index = -1, approving = '') {
  const row = index < 0 ? {} : info.value[kind][index]
  edit.value =
    kind === 'users'
      ? {
          kind,
          index,
          user_id: row.user_id || '',
          sites: [...(row.sites || [])],
          accounts: [],
          search: '',
        }
      : {
          kind,
          index,
          choices: [],
          approving,
          search: '',
          members: info.value.users
            .filter((u) => owner(u) || u.sites.includes(row.domain))
            .map((u) => u.user_id),
        }
  invalid.value = ''
  dialog.value.showModal()
  if (kind === 'users') refreshAccounts()
  else refreshSites()
}
function apply() {
  const { kind, index } = edit.value
  const { sites, users } = info.value
  const fail = (msg) => {
    invalid.value = msg
  }
  if (kind === 'users') {
    if (!selection.value) return fail('请选择面板管理员')
    if (!edit.value.sites.length) return fail('请至少勾选一个站点')
    const row = { ...selection.value, sites: [...edit.value.sites] }
    if (index < 0) users.push(row)
    else users[index] = row
  } else {
    if (!selectedSite.value) return fail('请选择站点和网站根目录')
    const { domain, root } = selectedSite.value
    if (edit.value.approving) decide(root, 'approved')
    const old = sites[index]?.domain
    for (const u of users) {
      const include = owner(u) || edit.value.members.includes(u.user_id)
      if (u.sites.includes(old)) {
        u.sites = include
          ? u.sites.map((d) => (d === old ? domain : d))
          : u.sites.filter((d) => d !== old)
      } else if (include) u.sites.push(domain)
    }
    sites[index < 0 ? sites.length : index] = { domain, root }
  }
  notice.value = error.value = ''
  dialog.value.close()
}
function remove(kind, index) {
  const row = info.value[kind][index]
  if (kind === 'users') {
    if (
      owner(row) ||
      !window.confirm('移除 ' + row.username + ' 的全部文件管理权限？面板账号会保留。')
    )
      return
  } else {
    if (
      info.value.sites.length === 1 ||
      !window.confirm('移除 ' + row.domain + ' 的站点授权？网站文件及备份会保留。')
    )
      return
    for (const u of info.value.users) u.sites = u.sites.filter((d) => d !== row.domain)
  }
  info.value[kind].splice(index, 1)
  notice.value = error.value = ''
}
async function save(change) {
  if (busy.value) return
  if (change && dirty.value) {
    error.value = '请先保存或放弃当前更改'
    return
  }
  const empty = info.value.users.find((u) => !u.sites.length)
  if (!change && empty) {
    error.value = '请为 ' + empty.username + ' 勾选站点，或移除该管理员'
    return
  }
  const label = change
    ? '恢复到 ' + time(change.at) + ' 变更前的目录白名单、账号和站点配置？网站内容不会变化。'
    : '确认保存授权和目录白名单？勾选的账号可对相应站点读写文件、发布、恢复及删除备份。'
  if (!window.confirm(label + ' 当前配置会自动备份。')) return
  const body = {
    revision: info.value.revision,
    ...(change ? { restore: change.id } : JSON.parse(value())),
  }
  error.value = notice.value = ''
  busy.value = true
  try {
    if (!change) {
      const previous = JSON.parse(original.value).users
      const added = body.users.filter((u) => !previous.some((p) => sameAccount(p, u)))
      if (added.length) {
        let active
        try {
          active = await listAdmins()
        } catch {
          throw Error(unavailable)
        }
        if (added.some((u) => !active.some((a) => sameAccount(a, u))))
          throw Error('所选账号已改名、停用或不再是管理员，请重新选择。')
      }
    }
    await api.post('/management', body, {
      headers: { 'X-Website-Files': '1', 'Content-Type': 'application/json' },
    })
    await load(change ? '已恢复配置并立即生效' : '授权已保存并立即生效')
  } catch (e) {
    error.value = failure(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <fieldset class="wf-access" :disabled="busy" :aria-busy="busy">
    <header>
      <button @click="back">← 文件管理</button><strong>授权管理</strong>
      <span v-if="info" class="wf-role">超级管理员 · {{ info.policy.username }}</span>
    </header>
    <div class="wf-tabs">
      <button
        v-for="(name, i) in tabs"
        :key="name"
        :class="{ selected: tab === i }"
        @click="selectTab(i)"
      >
        {{ name }}
      </button>
    </div>
    <aside v-if="busy || error || (!dirty && notice)" :class="{ bad: error }" role="status">
      {{ busy ? '正在处理…' : error || notice }}
    </aside>
    <button v-if="!info && !busy" @click="load()">重新加载</button>
    <template v-if="info">
      <div v-if="tab === 0">
        <div class="wf-access-line">
          <p>勾选后可管理该站点的文件、发布和备份。超级管理员由服务器指定。</p>
          <button class="primary" @click="show('users')">＋ 添加管理员</button>
        </div>
        <div class="wf-table">
          <table>
            <thead>
              <tr>
                <th>面板账号</th>
                <th v-for="s in info.sites" :key="s.domain">{{ s.domain }}</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(u, i) in info.users" :key="u.user_id">
                <td>
                  <b>{{ u.username }}</b> <span class="wf-id">#{{ u.user_id }}</span>
                </td>
                <td v-for="s in info.sites" :key="s.domain">
                  <label class="wf-check">
                    <input
                      type="checkbox"
                      v-model="u.sites"
                      :value="s.domain"
                      :disabled="owner(u)"
                      :aria-label="u.username + ' · ' + s.domain"
                    />
                  </label>
                </td>
                <td>
                  <span class="wf-role" v-if="owner(u)">超级管理员</span>
                  <div class="wf-actions" v-else>
                    <button @click="show('users', i)">编辑</button
                    ><button class="danger" @click="remove('users', i)">移除</button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
      <div v-else-if="tab === 1">
        <div class="wf-access-line">
          <p>从服务器批准的目录中选择。修改映射只影响文件管理，不改动 Nginx 配置或网站文件。</p>
          <button class="primary" @click="show('sites')">＋ 添加站点</button>
        </div>
        <p v-if="!hasFreeRoot">
          所有已批准的目录都在使用中。<button @click="selectTab(2)">查看目录白名单</button>
        </p>
        <div class="wf-table">
          <table>
            <thead>
              <tr>
                <th>域名</th>
                <th>网站根目录</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(s, i) in info.sites" :key="s.domain">
                <td>{{ s.domain }}</td>
                <td>
                  <code>{{ s.root }}</code>
                </td>
                <td>
                  <div class="wf-actions">
                    <button @click="show('sites', i)">编辑</button
                    ><button
                      class="danger"
                      :disabled="info.sites.length === 1"
                      @click="remove('sites', i)"
                    >
                      移除
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
      <div v-else-if="tab === 2">
        <div class="wf-access-line">
          <p v-if="info.directories">
            审批范围 <code>{{ info.directory_base }}</code>
          </p>
          <p v-else>服务器未启用在线目录审批。以下为固定白名单。</p>
          <button v-if="info.directories" :disabled="scanning" @click="scanDirectories">
            {{ scanning ? '正在读取…' : '刷新站点' }}
          </button>
        </div>
        <p v-if="info.directories">
          只列出范围内的静态网站目录。使用中的目录需要先解除站点映射并保存。移除不会删除文件或备份。
        </p>
        <aside v-if="scanError" class="bad" role="alert">{{ scanError }}</aside>
        <div class="wf-table">
          <table class="wf-roots">
            <thead>
              <tr>
                <th>网站根目录与域名</th>
                <th>状态</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in directoryRows" :key="row.root">
                <td>
                  <code>{{ row.root }}</code>
                  <div class="wf-domain">{{ row.names.join('、') }}</div>
                </td>
                <td>
                  <span class="wf-role" :class="{ pending: row.status === '待批准' }">{{
                    row.status
                  }}</span>
                </td>
                <td>
                  <div class="wf-actions">
                    <button v-if="row.locked" @click="selectTab(1)">查看站点</button>
                    <template v-else-if="info.directories">
                      <template v-if="row.status === '待批准'">
                        <button @click="approveAndAdd(row.root)">批准并添加</button>
                        <button @click="decide(row.root, 'approved')">仅批准</button>
                        <button class="danger" @click="decide(row.root, 'rejected')">拒绝</button>
                      </template>
                      <button v-else-if="row.status === '已拒绝'" @click="decide(row.root)">
                        撤销拒绝
                      </button>
                      <button v-else class="danger" @click="decide(row.root)">移除</button>
                    </template>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
      <div v-else>
        <p>最近 30 次变更。恢复会还原该次变更前的目录白名单、账号与站点授权，并另存当前配置。</p>
        <div v-if="!info.history.length" class="wf-empty">暂时没有变更记录</div>
        <article v-for="c in info.history" :key="c.id">
          <div class="wf-access-line">
            <b>{{ c.action }}</b
            ><span>{{ time(c.at) }} · {{ c.by }}</span
            ><button :disabled="!!dirty" @click="save(c)">恢复到变更前</button>
          </div>
          <div v-for="line in c.changes" :key="line">{{ line }}</div>
        </article>
      </div>
      <footer>
        <span>{{ info.users.length }} 位管理员 · {{ info.sites.length }} 个站点</span>
        <div class="wf-actions">
          <span v-if="dirty">有未保存的修改</span>
          <button @click="discard() && load()">{{ dirty ? '放弃更改' : '重新加载' }}</button>
          <button class="primary" :disabled="!dirty" @click="save()">保存更改</button>
        </div>
      </footer>
    </template>
    <dialog ref="dialog" @close="edit = null">
      <form v-if="edit" @submit.prevent="apply">
        <strong
          >{{ edit.index < 0 ? '添加' : '编辑'
          }}{{ edit.kind === 'users' ? '管理员' : '站点' }}</strong
        >
        <template v-if="edit.kind === 'users'">
          <p v-if="edit.index >= 0">
            正在编辑 {{ info.users[edit.index].username }}。切换账号将转交勾选的站点权限。
          </p>
          <p v-else>仅显示已启用且尚未授权的 Nginx UI 管理员。</p>
          <div class="wf-access-line">
            <b>面板账号</b>
            <button type="button" :disabled="edit.loading" @click="refreshAccounts">
              刷新列表
            </button>
          </div>
          <p v-if="edit.loading" role="status">正在读取用户列表…</p>
          <aside class="bad" v-else-if="edit.failed" role="alert">{{ unavailable }}</aside>
          <template v-else>
            <input
              v-model="edit.search"
              placeholder="搜索用户名"
              aria-label="搜索用户名"
              autocomplete="off"
              @input="edit.user_id = ''"
            />
            <div v-if="options.length" class="wf-choices" role="radiogroup" aria-label="面板账号">
              <label
                v-for="account in options"
                :key="account.user_id"
                :class="{ chosen: edit.user_id === account.user_id }"
              >
                <input
                  type="radio"
                  name="wf-user"
                  v-model="edit.user_id"
                  :value="account.user_id"
                />
                <span>{{ account.username }}</span
                ><small>#{{ account.user_id }}</small>
              </label>
            </div>
            <p v-else role="status">
              {{
                edit.search.trim()
                  ? '没有匹配的管理员'
                  : '暂无可选管理员。请先在 Nginx UI 中添加或启用管理员，再刷新列表。'
              }}
            </p>
            <template v-if="selection">
              <b>站点授权</b>
              <div class="wf-choices">
                <label v-for="s in info.sites" :key="s.domain">
                  <input type="checkbox" v-model="edit.sites" :value="s.domain" />
                  <span>{{ s.domain }}</span>
                </label>
              </div>
            </template>
          </template>
        </template>
        <template v-else>
          <p v-if="edit.index >= 0">
            正在编辑 {{ info.sites[edit.index].domain }}。请核对新目录及保留的管理员。
          </p>
          <p v-else-if="edit.approving">
            核对域名和目录后勾选管理员。点击「保存更改」时会同时批准目录并添加站点。
          </p>
          <p v-else>仅显示已启用、目录已获批准且尚未添加的静态站点。</p>
          <div class="wf-access-line">
            <b>Nginx UI 站点</b>
            <button type="button" :disabled="edit.loading" @click="refreshSites">刷新列表</button>
          </div>
          <p v-if="edit.loading" role="status">正在识别域名和网站根目录…</p>
          <aside v-else-if="edit.failed" class="bad" role="alert">
            读取失败，请检查面板站点和插件的站点及配置读取权限。
          </aside>
          <template v-else>
            <p v-if="edit.skipped" role="status">
              有 {{ edit.skipped }} 个站点配置无法读取，已跳过。
            </p>
            <input
              v-if="edit.choices.length"
              v-model="edit.search"
              placeholder="搜索站点、域名或目录"
              aria-label="搜索站点、域名或目录"
              autocomplete="off"
              @input="edit.choice = null"
            />
            <div
              v-if="siteOptions.length"
              class="wf-choices"
              role="radiogroup"
              aria-label="站点及根目录"
            >
              <label
                v-for="s in siteOptions"
                :key="s.domain + '|' + s.root"
                :class="{ chosen: edit.choice === s }"
              >
                <input type="radio" name="wf-site" v-model="edit.choice" :value="s" />
                <span
                  ><b>{{ s.domain }}</b
                  ><small v-if="s.name !== s.domain"> · {{ s.name }}</small
                  ><code>{{ s.root }}</code></span
                >
              </label>
            </div>
            <p v-else role="status">
              {{
                edit.search.trim()
                  ? '没有匹配的站点'
                  : !hasFreeRoot && edit.index < 0
                    ? '暂无可用目录，请前往「目录白名单」查看。'
                    : '暂无可选站点。请检查站点是否启用、静态根目录是否明确、已获批准且未被占用。'
              }}
            </p>
            <template v-if="selectedSite">
              <b>授权管理员</b>
              <div class="wf-choices">
                <label v-for="u in info.users" :key="u.user_id">
                  <input
                    type="checkbox"
                    v-model="edit.members"
                    :value="u.user_id"
                    :disabled="owner(u)"
                  />
                  <span>{{ u.username }}</span
                  ><small v-if="owner(u)">超级管理员</small>
                </label>
              </div>
            </template>
          </template>
        </template>
        <aside class="bad" v-if="invalid" role="alert">{{ invalid }}</aside>
        <div class="wf-end">
          <button type="button" @click="dialog.close()">取消</button
          ><button
            class="primary"
            :disabled="edit.kind === 'users' ? !selection || !edit.sites.length : !selectedSite"
          >
            确定
          </button>
        </div>
      </form>
    </dialog>
  </fieldset>
</template>
