<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api, errMsg, errStatus } from '../api'
import { useUser } from '../composables/useUser'
import { formatAgo, formatDay } from '../lib/format'
import type { Connection, Timeline } from '../types'

const { logout } = useUser()
const confirmAccount = ref(false)
const accountError = ref('')

async function deleteAccount() {
  busy.value = true
  accountError.value = ''
  try {
    await logout(true)
  } catch (e) {
    accountError.value = errMsg(e, 'Your account could not be deleted. Try again.')
    busy.value = false
  }
}

const timelines = ref<Timeline[] | null>(null)
const error = ref('')
const confirmId = ref<string | null>(null)
const busy = ref(false)

const mcpUrl = `${window.location.origin}/mcp`
const mcpCmd = `claude mcp add --scope user --transport http time-tells ${mcpUrl}`
const urlInput = ref<HTMLInputElement | null>(null)
const cmdInput = ref<HTMLInputElement | null>(null)
const copied = ref<'url' | 'cmd' | null>(null) // which Copy button shows "Copied"

const tabs = [
  { id: 'desktop', label: 'Claude Desktop' },
  { id: 'code', label: 'Claude Code' },
] as const
type TabId = (typeof tabs)[number]['id']
const TAB_KEY = 'tt.claudeTab'
function savedTab(): TabId {
  try {
    return localStorage.getItem(TAB_KEY) === 'code' ? 'code' : 'desktop'
  } catch {
    return 'desktop'
  }
}
const tab = ref<TabId>(savedTab())
const tabEls = ref<HTMLButtonElement[]>([])

function selectTab(id: TabId, focus = false) {
  tab.value = id
  try {
    localStorage.setItem(TAB_KEY, id)
  } catch {
    // storage blocked: the choice just isn't remembered
  }
  if (focus) tabEls.value[tabs.findIndex((t) => t.id === id)]?.focus()
}

function onTabKey(e: KeyboardEvent) {
  const i = tabs.findIndex((t) => t.id === tab.value)
  const next = { ArrowRight: i + 1, ArrowLeft: i - 1, Home: 0, End: tabs.length - 1 }[e.key]
  if (next === undefined) return
  e.preventDefault()
  selectTab(tabs[(next + tabs.length) % tabs.length].id, true)
}
const connections = ref<Connection[] | null>(null)
const connHidden = ref(false)
const connError = ref('')
const confirmConn = ref<string | null>(null)

async function copyUrl(which: 'url' | 'cmd' = 'url') {
  try {
    await navigator.clipboard.writeText(which === 'url' ? mcpUrl : mcpCmd)
    copied.value = which
    setTimeout(() => copied.value === which && (copied.value = null), 2000)
  } catch {
    ;(which === 'url' ? urlInput : cmdInput).value?.select() // no clipboard access: let the user copy by hand
  }
}

async function disconnect(c: Connection) {
  busy.value = true
  connError.value = ''
  try {
    await api.deleteConnection(c.id)
    connections.value = connections.value!.filter((x) => x.id !== c.id)
    confirmConn.value = null
  } catch (e) {
    connError.value = errMsg(e, `"${c.clientName}" could not be disconnected.`)
  } finally {
    busy.value = false
  }
}

onMounted(async () => {
  api.connections().then(
    (c) => (connections.value = c),
    (e) => {
      // 404: backend without MCP support yet, so hide the list
      if (errStatus(e) === 404) connHidden.value = true
      else connError.value = errMsg(e, 'Connected apps could not be loaded.')
    },
  )
  try {
    timelines.value = await api.timelines()
  } catch (e) {
    error.value = errMsg(e, 'Your timelines could not be loaded.')
  }
})

async function remove(t: Timeline) {
  busy.value = true
  error.value = ''
  try {
    await api.deleteTimeline(t.id)
    timelines.value = timelines.value!.filter((x) => x.id !== t.id)
    confirmId.value = null
  } catch (e) {
    error.value = errMsg(e, `"${t.title}" could not be deleted.`)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="head">
    <h1>Your timelines</h1>
    <RouterLink to="/create/timelines/new" class="btn btn-primary">New timeline</RouterLink>
  </div>

  <section class="claude" aria-labelledby="claude-h">
    <h2 id="claude-h">Use with Claude</h2>
    <p class="lead">
      Create and edit timelines by chatting with Claude. Add Time Tells as a connector once, then ask Claude to build a
      timeline.
    </p>
    <div class="tabs" role="tablist" aria-label="Claude app">
      <button
        v-for="(t, i) in tabs"
        :id="`claude-tab-${t.id}`"
        :key="t.id"
        :ref="(el) => (tabEls[i] = el as HTMLButtonElement)"
        type="button"
        role="tab"
        class="tab"
        :aria-selected="tab === t.id"
        :aria-controls="`claude-panel-${t.id}`"
        :tabindex="tab === t.id ? 0 : -1"
        @click="selectTab(t.id)"
        @keydown="onTabKey"
      >
        {{ t.label }}
      </button>
    </div>
    <div
      v-show="tab === 'desktop'"
      id="claude-panel-desktop"
      class="panel"
      role="tabpanel"
      aria-labelledby="claude-tab-desktop"
    >
      <div class="url">
        <label for="mcp-url" class="visually-hidden">Connector URL</label>
        <input id="mcp-url" ref="urlInput" type="text" :value="mcpUrl" readonly @focus="urlInput?.select()" />
        <button type="button" class="btn" @click="copyUrl('url')">{{ copied === 'url' ? 'Copied' : 'Copy' }}</button>
      </div>
      <ol class="steps">
        <li>
          In Claude (also works on claude.ai), open <strong>Settings → Connectors → Add custom connector</strong>.
        </li>
        <li>Paste the URL and add it.</li>
        <li>Sign in and choose <strong>Allow</strong>.</li>
      </ol>
    </div>
    <div v-show="tab === 'code'" id="claude-panel-code" class="panel" role="tabpanel" aria-labelledby="claude-tab-code">
      <div class="url">
        <label for="mcp-cmd" class="visually-hidden">Command</label>
        <input id="mcp-cmd" ref="cmdInput" type="text" :value="mcpCmd" readonly @focus="cmdInput?.select()" />
        <button type="button" class="btn" @click="copyUrl('cmd')">{{ copied === 'cmd' ? 'Copied' : 'Copy' }}</button>
      </div>
      <ol class="steps">
        <li>Run this command in your terminal.</li>
        <li>Start Claude Code and run <code>/mcp</code>.</li>
        <li>Choose <strong>time-tells</strong>, then <strong>Authenticate</strong>, sign in and choose <strong>Allow</strong>.</li>
      </ol>
    </div>
    <span class="visually-hidden" aria-live="polite">{{ copied ? 'Copied' : '' }}</span>
    <p class="example">Make a timeline of the Apollo program with 8 events and a full story for the Moon landing.</p>

    <div v-if="!connHidden" class="conns">
      <h3>Connected apps</h3>
      <p v-if="connError" class="error" role="alert">{{ connError }}</p>
      <p v-if="!connections && !connError" class="muted" aria-live="polite">Loading…</p>
      <p v-else-if="connections && !connections.length" class="muted">No apps connected yet.</p>
      <ul v-else-if="connections" class="rows">
        <li v-for="c in connections" :key="c.id" class="row">
          <div class="info">
            <span class="name">{{ c.clientName }}</span>
            <span class="meta">
              Connected {{ formatDay(c.createdAt) }} ·
              {{ c.lastUsedAt ? `Last used ${formatAgo(c.lastUsedAt)}` : 'Never used' }}
            </span>
          </div>
          <div
            v-if="confirmConn === c.id"
            class="actions confirm"
            role="group"
            :aria-label="`Confirm disconnecting ${c.clientName}`"
          >
            <span>Disconnect this app? It can no longer change your timelines.</span>
            <button type="button" class="btn btn-danger-solid" :disabled="busy" @click="disconnect(c)">Disconnect</button>
            <button type="button" class="btn" :disabled="busy" @click="confirmConn = null">Cancel</button>
          </div>
          <div v-else class="actions">
            <button type="button" class="btn btn-danger" @click="confirmConn = c.id">Disconnect</button>
          </div>
        </li>
      </ul>
    </div>
  </section>

  <p v-if="error" class="error" role="alert">{{ error }}</p>

  <p v-if="!timelines && !error" class="muted" aria-live="polite">Loading…</p>

  <div v-else-if="timelines && !timelines.length" class="empty">
    <h2>Start your first timeline</h2>
    <p>A timeline is a page of events in date order. Give it a title, then add events with text and pictures.</p>
    <RouterLink to="/create/timelines/new" class="btn btn-primary">Create a timeline</RouterLink>
  </div>

  <ul v-else-if="timelines" class="rows">
    <li v-for="t in timelines" :key="t.id" class="row">
      <div class="info">
        <RouterLink :to="`/create/timelines/${t.id}`" class="title">{{ t.title }}</RouterLink>
        <span class="meta">/t/{{ t.slug }}, {{ t.eventCount ?? 0 }} {{ t.eventCount === 1 ? 'event' : 'events' }}{{ t.public ? '' : ', hidden from home page' }}</span>
      </div>
      <div v-if="confirmId === t.id" class="actions confirm" role="group" :aria-label="`Confirm deleting ${t.title}`">
        <span>Delete this timeline and all its events?</span>
        <button type="button" class="btn btn-danger-solid" :disabled="busy" @click="remove(t)">Delete</button>
        <button type="button" class="btn" :disabled="busy" @click="confirmId = null">Cancel</button>
      </div>
      <div v-else class="actions">
        <RouterLink :to="`/create/timelines/${t.id}`" class="btn">Edit</RouterLink>
        <RouterLink :to="`/t/${t.slug}`" class="btn">View page</RouterLink>
        <button type="button" class="btn btn-danger" @click="confirmId = t.id">Delete</button>
      </div>
    </li>
  </ul>

  <section class="account" aria-labelledby="account-h">
    <h2 id="account-h">Delete account</h2>
    <p class="muted">This deletes all your timelines, events, images and app connections. You cannot undo it.</p>
    <p v-if="accountError" class="error" role="alert">{{ accountError }}</p>
    <div v-if="confirmAccount" class="actions confirm" role="group" aria-label="Confirm deleting your account">
      <span>Delete your account and all your data for good?</span>
      <button type="button" class="btn btn-danger-solid" :disabled="busy" @click="deleteAccount">Delete everything</button>
      <button type="button" class="btn" :disabled="busy" @click="confirmAccount = false">Cancel</button>
    </div>
    <div v-else class="actions">
      <button type="button" class="btn btn-danger" @click="confirmAccount = true">Delete account</button>
    </div>
  </section>
</template>

<style scoped>
.head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  flex-wrap: wrap;
  margin-bottom: 1.5rem;
}
h1 {
  font-size: 2rem;
}
.muted {
  color: var(--muted);
}
.error {
  margin-bottom: 1rem;
}
.empty {
  display: grid;
  justify-items: start;
  gap: 0.75rem;
  padding: 2.5rem 2rem;
  border: 1px dashed var(--rule);
  border-radius: var(--radius);
}
.empty h2 {
  font-size: 1.5rem;
}
.empty p {
  color: var(--muted);
  max-width: var(--measure);
}
.rows {
  list-style: none;
  margin: 0;
  padding: 0;
  border-top: 1px solid var(--rule);
}
.row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem 1.5rem;
  flex-wrap: wrap;
  padding: 0.9rem 0;
  border-bottom: 1px solid var(--rule);
}
.info {
  display: grid;
  min-width: 0;
}
.title {
  font-family: var(--serif);
  font-size: 1.25rem;
  color: var(--ink);
  text-decoration: none;
}
.title:hover {
  text-decoration: underline;
}
.meta {
  font-size: 0.875rem;
  color: var(--muted);
  overflow-wrap: anywhere;
}
.actions {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  flex-wrap: wrap;
}
.account {
  display: grid;
  justify-items: start;
  gap: 0.75rem;
  margin-top: 4rem;
}
.account h2 {
  font-size: 1.25rem;
}
.confirm span {
  font-size: 0.875rem;
  color: var(--danger);
}
.claude {
  display: grid;
  gap: 0.75rem;
  padding: 1.25rem 1.5rem;
  margin-bottom: 2.5rem;
  background: var(--surface);
  border: 1px solid var(--rule);
  border-radius: var(--radius);
  box-shadow: var(--shadow);
}
.claude h2 {
  font-size: 1.5rem;
}
.lead,
.example {
  max-width: var(--measure);
}
.url {
  display: flex;
  gap: 0.5rem;
  max-width: 32rem;
}
.url input {
  flex: 1;
  min-width: 0;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 0.875rem;
}
.tabs {
  display: flex;
  gap: 1.25rem;
  border-bottom: 1px solid var(--rule);
}
.tab {
  font: inherit;
  font-size: 0.9375rem;
  font-weight: 500;
  padding: 0.4rem 0.1rem;
  margin-bottom: -1px;
  background: none;
  border: 0;
  border-bottom: 2px solid transparent;
  color: var(--muted);
  cursor: pointer;
}
.tab:hover {
  color: var(--ink);
}
.tab[aria-selected='true'] {
  color: var(--ink);
  border-bottom-color: var(--accent);
}
.panel {
  display: grid;
  gap: 0.75rem;
}
.steps code {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 0.875em;
  background: var(--accent-soft);
  border-radius: var(--radius-sm);
  padding: 0.1em 0.35em;
}
.steps {
  margin: 0;
  padding-left: 1.4rem;
}
.example {
  color: var(--muted);
  font-style: italic;
}
.conns {
  display: grid;
  gap: 0.5rem;
  margin-top: 0.5rem;
}
.conns h3 {
  font-size: 1.125rem;
}
.conns .error {
  margin: 0;
}
.name {
  font-weight: 500;
}
</style>
