<script setup>
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import Access from './Access.vue'
import './style.css'
const { api, listAdmins } = defineProps({ api: Object, listAdmins: Function })
const sites = ref([])
const canManage = ref(false)
const managing = ref(false)
const site = ref(''),
  dir = ref(''),
  rows = ref([]),
  historyTab = ref(false),
  search = ref(''),
  ready = ref(false)
const busy = ref(''),
  error = ref(''),
  message = ref(''),
  upload = ref(),
  bundle = ref(),
  dialog = ref()
const mode = ref(''),
  current = ref({}),
  input = ref(''),
  content = ref(''),
  photo = ref('')
const parts = computed(() => (dir.value ? dir.value.split('/') : []))
const visible = computed(() =>
  rows.value.filter((r) => r.Name.toLowerCase().includes(search.value.trim().toLowerCase())),
)
const join = (name) => [dir.value, name].filter(Boolean).join('/')
const stamp = (t) => new Date(t).toLocaleString('sv-SE')
function size(n) {
  const unit = n ? Math.min(3, Math.floor(Math.log(n) / Math.log(1024))) : 0
  return (n / 1024 ** unit).toFixed(unit ? 1 : 0) + ' ' + ['B', 'KB', 'MB', 'GB'][unit]
}
function type(r) {
  if (historyTab.value) return 'backup'
  if (r.Dir) return 'folder'
  if (/\.(png|jpe?g|webp|gif|bmp)$/i.test(r.Name) && r.Size <= 16 * 1024 ** 2) return 'image'
  if (
    /\.(html?|css|js|mjs|txt|md|xml|json|svg|csv|map|webmanifest)$/i.test(r.Name) &&
    r.Size <= 2 * 1024 ** 2
  )
    return 'edit'
  return /\.zip$/i.test(r.Name) ? 'archive' : 'file'
}
const home = (r) => !dir.value && /^index\.html$/i.test(r.Name)
const labels = {
  mkdir: '新建文件夹',
  create: '新建文件',
  rename: '重命名',
  remove: '删除',
  edit: '编辑',
  unzip: '解压到新文件夹',
  publish: '发布 ZIP',
  restore: '恢复备份',
  'backup-remove': '删除备份',
  image: '图片预览',
}
const destructive = computed(() => ['restore', 'publish', 'backup-remove'].includes(mode.value))
const params = (p) => ({ params: { site: site.value, ...p }, timeout: 180000 })
async function get(op, p = {}, binary = false) {
  return (await api.get('/' + op, { ...params(p), responseType: binary ? 'blob' : 'json' })).data
}
async function post(op, p = {}, data = new Blob(), headers = {}) {
  return (
    await api.post('/' + op, data, {
      ...params(p),
      headers: { 'X-Website-Files': '1', 'Content-Type': 'application/octet-stream', ...headers },
    })
  ).data
}
async function transfer(op, params, file) {
  const chunk = 4 * 1024 ** 2
  if (file.size <= chunk) return post(op, params, file)
  if (!globalThis.crypto?.subtle) throw Error('大文件校验需要通过本机地址或 HTTPS 打开面板')
  const target = site.value
  const label = busy.value
  busy.value = '正在校验 ' + file.name
  const hash = await crypto.subtle.digest('SHA-256', await file.arrayBuffer())
  const digest = Array.from(new Uint8Array(hash), (b) => b.toString(16).padStart(2, '0')).join('')
  let token = ''
  for (let offset = 0; offset < file.size; offset += chunk) {
    const end = Math.min(offset + chunk, file.size)
    busy.value = label + ' · 分片 ' + (1 + offset / chunk) + ' / ' + Math.ceil(file.size / chunk)
    const result = await post(
      op + '-part',
      { ...params, site: target, offset, total: file.size },
      file.slice(offset, end),
      { 'X-Upload-SHA256': digest, 'X-Upload-ID': token },
    )
    if (end === file.size) return result
    if (!result?.transfer || result.next !== end) throw Error('分片未确认，请重新上传')
    token = result.transfer
  }
}
async function run(label, fn) {
  if (busy.value) return
  busy.value = label
  error.value = message.value = ''
  try {
    await fn()
  } catch (e) {
    let s = e.response?.data
    if (s instanceof Blob) s = await s.text()
    error.value =
      typeof s === 'string' && s.length < 240
        ? s
        : s?.message || e.message || '操作失败，请刷新后重试'
  } finally {
    busy.value = ''
  }
}
async function read() {
  ready.value = false
  const data = historyTab.value
    ? await get('versions')
    : (await get('list', { path: dir.value })).items
  if (!Array.isArray(data)) throw Error('未读取到目录，请刷新面板')
  rows.value = data
  ready.value = true
}
function visit(path = '', versions = false, domain = site.value) {
  run('正在读取', async () => {
    dir.value = path
    site.value = domain
    historyTab.value = versions
    rows.value = []
    search.value = ''
    await read()
  })
}
function refresh() {
  visit(dir.value, historyTab.value)
}
function release() {
  if (photo.value) URL.revokeObjectURL(photo.value)
  photo.value = ''
}
function close() {
  dialog.value.close()
  mode.value = ''
  release()
  content.value = input.value = error.value = ''
  current.value = {}
}
onBeforeUnmount(release)
async function initialize() {
  await run('正在读取站点', async () => {
    const { sites: data, manage } = await get('session')
    if (!Array.isArray(data) || !data.length) throw Error('未配置站点')
    canManage.value = manage === true
    dir.value = search.value = ''
    rows.value = []
    historyTab.value = false
    sites.value = data
    site.value = data[0]
    await read()
  })
}
function leaveAccess() {
  managing.value = false
  sites.value = []
  initialize()
}
onMounted(initialize)
let bom = false,
  crlf = false,
  original = ''
function show(op, r = {}) {
  run('正在打开', async () => {
    input.value = op === 'rename' ? r.Name : op === 'unzip' ? r.Name.replace(/\.zip$/i, '') : ''
    current.value = r
    content.value = original = ''
    if (op === 'edit' || op === 'image') {
      const b = await get('download', { path: join(r.Name) }, true)
      if (op === 'image')
        photo.value = URL.createObjectURL(
          b.slice(
            0,
            b.size,
            'image/' + r.Name.split('.').pop().toLowerCase().replace(/^jpg$/, 'jpeg'),
          ),
        )
      else {
        const a = new Uint8Array(await b.arrayBuffer())
        bom = a[0] === 239 && a[1] === 187 && a[2] === 191
        const s = new TextDecoder('utf-8', { fatal: true }).decode(a)
        crlf = s.includes('\r\n')
        original = content.value = s.replace(/\r\n/g, '\n')
      }
    }
    mode.value = op
    dialog.value.showModal()
  })
}
function confirmAction() {
  const op = mode.value,
    r = current.value
  run('正在处理', async () => {
    let data,
      action = op,
      p = { path: r.Name ? join(r.Name) : undefined, tag: r.Tag }
    if (destructive.value) {
      p = { confirm: input.value, tag: r.Tag }
      if (op === 'publish') data = r.file
      else p.name = r.Name
    } else if (['mkdir', 'create', 'rename', 'unzip'].includes(op)) {
      if (!input.value.trim() || /[\\/]/.test(input.value))
        throw Error('请输入单个文件或文件夹名称')
      if (op === 'rename' || op === 'unzip') p.name = input.value
      else p.path = join(input.value)
      if (op === 'create') {
        action = 'upload'
        data = new Blob([content.value])
      }
    } else if (op === 'edit')
      data = new Blob([
        bom ? '\ufeff' : '',
        crlf ? content.value.replace(/\n/g, '\r\n') : content.value,
      ])
    const result = op === 'publish' ? await transfer(action, p, data) : await post(action, p, data)
    close()
    if (['publish', 'restore'].includes(op)) dir.value = ''
    message.value =
      labels[op] + '成功' + (typeof result === 'string' ? '，原版本已备份为 ' + result : '')
    search.value = ''
    await read()
  })
}
function sendFiles(e, publish = false) {
  const files = [...e.target.files]
  e.target.value = ''
  if (!files.length) return
  if (files.some((f) => f.size > 128 * 1024 ** 2)) {
    error.value = '单文件上限 128 MB'
    return
  }
  if (publish) {
    show('publish', { Name: files[0].name, file: files[0] })
    return
  }
  run('正在上传', async () => {
    let n = 0
    try {
      for (const f of files) {
        busy.value = '正在上传 ' + (n + 1) + ' / ' + files.length + ' · ' + f.name
        await transfer('upload', { path: join(f.name) }, f)
        n++
      }
    } finally {
      message.value = '已上传 ' + n + ' 个文件'
      await read()
    }
  })
}
function save(r) {
  run('正在下载', async () => {
    const a = document.createElement('a')
    const b = historyTab.value
      ? await get('backup-download', { name: r.Name }, true)
      : await get(r.Dir ? 'zip' : 'download', { path: join(r.Name) }, true)
    a.download = r.Dir ? r.Name + '.zip' : r.Name
    a.href = URL.createObjectURL(b)
    a.click()
    setTimeout(() => URL.revokeObjectURL(a.href), 30000)
  })
}
function open(r) {
  const k = type(r)
  if (r.Dir) visit(join(r.Name))
  else if (k === 'edit' || k === 'image') show(k, r)
  else save(r)
}
function backup() {
  run('正在备份', async () => {
    const n = await post('backup')
    message.value = '已备份 ' + n
    await read()
  })
}
</script>

<template>
  <section class="wf-manager" :aria-busy="!!busy">
    <Access v-if="managing" :api="api" :list-admins="listAdmins" @back="leaveAccess" />
    <aside v-else-if="!sites.length" role="status">
      {{ busy || error }} <button :disabled="!!busy" @click="initialize">重试</button>
    </aside>
    <fieldset v-else :disabled="!!busy">
      <header>
        <strong>文件管理</strong>
        <nav>
          <button
            v-for="s of sites"
            :key="s"
            :class="{ chosen: s === site }"
            @click="visit('', false, s)"
          >
            {{ s }}
          </button>
        </nav>
        <a :href="'https://' + site + '/'" target="_blank" rel="noopener noreferrer">访问官网 ↗</a>
      </header>
      <div class="wf-tabs">
        <button :class="{ selected: !historyTab }" @click="visit(dir)">网站文件</button
        ><button :class="{ selected: historyTab }" @click="visit(dir, true)">备份与发布</button>
        <button v-if="canManage" @click="managing = true">授权管理</button>
      </div>
      <div class="wf-bar">
        <template v-if="!historyTab">
          <button class="primary" :disabled="!ready" @click="upload.click()">↑ 上传文件</button>
          <input hidden multiple type="file" ref="upload" @change="sendFiles($event)" />
          <button :disabled="!ready" @click="show('mkdir')">新建文件夹</button>
          <button :disabled="!ready" @click="show('create')">新建文件</button>
        </template>
        <template v-else>
          <button class="primary" :disabled="!ready" @click="backup">立即备份</button>
          <button :disabled="!ready" @click="bundle.click()">发布 ZIP</button>
          <input hidden type="file" ref="bundle" accept=".zip" @change="sendFiles($event, true)" />
        </template>
        <input type="search" v-model="search" placeholder="按名称筛选" aria-label="按名称筛选" />
        <button @click="refresh">刷新</button>
      </div>
      <div class="wf-path" v-if="!historyTab">
        <button @click="visit()">{{ site }}</button
        ><template v-for="(p, i) in parts" :key="i">
          / <button @click="visit(parts.slice(0, i + 1).join('/'))">{{ p }}</button></template
        >
      </div>
      <p v-else>备份保存在公开目录之外，最多保留 30 份。发布或恢复前会自动备份当前网站。</p>
      <aside v-if="!mode && (busy || error || message)" :class="{ bad: error }" role="status">
        {{ busy || error || message }}
      </aside>
      <div class="wf-table">
        <table>
          <thead>
            <tr>
              <th>{{ historyTab ? '备份名称' : '名称' }}</th>
              <th>大小</th>
              <th>修改时间</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="r in visible" :key="r.Name">
              <td>
                <button class="wf-file" @click="open(r)">
                  <svg viewBox="0 0 24 24" width="19" height="19" aria-hidden="true">
                    <path v-if="r.Dir" fill="#f2b83c" d="M2 4h8l2 3h10v13H2z" />
                    <path
                      v-else
                      stroke="currentColor"
                      stroke-width="1.6"
                      fill="none"
                      d="M5 2h9l5 5v15H5z M14 2v6h5 M8 12h8 M8 16h6"
                    /></svg
                  >{{ r.Name }}
                </button>
              </td>
              <td>{{ r.Dir ? '—' : size(r.Size) }}</td>
              <td>{{ stamp(r.Time) }}</td>
              <td>
                <div class="wf-actions">
                  <button v-if="['edit', 'image'].includes(type(r))" @click="open(r)">
                    {{ type(r) === 'edit' ? '编辑' : '预览' }}
                  </button>
                  <button @click="save(r)">{{ r.Dir ? '打包下载' : '下载' }}</button>
                  <button v-if="type(r) === 'archive'" @click="show('unzip', r)">解压</button>
                  <button v-if="historyTab" @click="show('restore', r)">恢复</button>
                  <button v-else-if="!home(r)" @click="show('rename', r)">重命名</button>
                  <button
                    v-if="historyTab || !home(r)"
                    class="danger"
                    @click="show(historyTab ? 'backup-remove' : 'remove', r)"
                  >
                    删除
                  </button>
                </div>
              </td>
            </tr>
            <tr v-if="ready && !visible.length">
              <td colspan="4" class="wf-empty">
                {{
                  search
                    ? '无匹配项'
                    : historyTab
                      ? '暂无备份，可点击「立即备份」创建第一份'
                      : '空文件夹'
                }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <footer>
        共 {{ visible.length }} 项
        <span v-if="!historyTab">上传不覆盖同名文件，单文件上限 128 MB。线上修改即时生效。</span>
      </footer>
    </fieldset>
    <dialog
      ref="dialog"
      :class="{ large: ['edit', 'image', 'create'].includes(mode) }"
      @cancel.prevent="!busy && close()"
    >
      <form @submit.prevent="confirmAction">
        <strong>{{ labels[mode] }} · {{ site }}</strong>
        <p v-if="current.Name">{{ destructive ? current.Name : join(current.Name) }}</p>
        <p v-if="mode === 'remove'">确认删除此项？仅可删除文件或空文件夹，操作无法撤销。</p>
        <template v-if="destructive">
          <p class="danger">
            {{
              mode === 'backup-remove'
                ? '永久删除此备份。'
                : '将替换整站内容并移除旧文件，操作前自动备份。'
            }}{{ mode === 'publish' ? 'ZIP 根目录必须包含 index.html。' : '' }}
          </p>
          <label>输入 {{ site }} 以确认<input v-model="input" required autocomplete="off" /></label
        ></template>
        <label v-else-if="['mkdir', 'create', 'rename', 'unzip'].includes(mode)"
          >名称<input v-model="input" required maxlength="210" autocomplete="off"
        /></label>
        <textarea
          v-if="['edit', 'create'].includes(mode)"
          v-model="content"
          spellcheck="false"
          wrap="off"
          aria-label="文件内容"
          placeholder="输入 UTF-8 文本"
        ></textarea>
        <img v-if="photo" :src="photo" :alt="current.Name" />
        <aside v-if="error || busy" :class="{ bad: error }" role="status">
          {{ busy || error }}
        </aside>
        <div class="wf-end">
          <button type="button" @click="close" :disabled="!!busy">
            {{ photo ? '关闭' : '取消' }}
          </button>
          <button
            v-if="!photo"
            type="submit"
            class="primary"
            :disabled="
              !!busy || (destructive && input !== site) || (mode === 'edit' && content === original)
            "
          >
            {{ ['edit', 'create'].includes(mode) ? '保存到线上' : '确认' + labels[mode] }}
          </button>
        </div>
      </form>
    </dialog>
  </section>
</template>
