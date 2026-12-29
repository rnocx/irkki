<script lang="ts">
  import { onMount, tick } from 'svelte'

  import { activitySummary, applyTheme, updateTab, type Theme } from './activity'
  import Settings from './Settings.svelte'
  import Divider from './Divider.svelte'
  import { preferences, adjacent } from './preferences'
  import Switcher from './Switcher.svelte'
  import { parseCommand, type Destination } from './commands'
  import Sharing from './Sharing.svelte'
  import { bytes, literal, needsReview, type Target } from './sharing'
  import MessageInput from './MessageInput.svelte'
  import { remember, type History } from './composer'
  import Preview from './Preview.svelte'
  import { fragments, previewable } from './links'
  import { body, cells, groupRows, type Line } from './art'

  type Member = { Away?:boolean; Nick: string; Prefix: string }
  type Channel = {
    Typing?:string; Label: string; OwnNick: string; Group: number; Server: string; Muted: boolean
    ID: number; Target: number; ReadTarget: number; UnreadDepth: number; Private: boolean; HasOlder: boolean; HasSaved: boolean; SavedLines?:number; HistoryError?:boolean; Name: string; Topic: string; Unread: number; Highlights: number
    Lines: Line[] | null; Members: Member[] | null
  }
  type Network = { ID: number; JoinTarget: number; CanQuery: boolean; Name: string; Connected: boolean; Buffers: Channel[] | null }
  type Mention = { Network:number; Buffer:number; Line:Line }
  type Snapshot = { Mentions?:Mention[]; Theme:Theme; Revision: number; Networks: Network[] | null }

  let {session}: {session:string} = $props()
  let networks = $state.raw<Network[]>([])
  let network = $state(0), buffer = $state(0)
  const supportsAlerts = typeof Notification !== 'undefined'
  let notify = $state(false)
  let notification: Notification | undefined
  function closeNotification() {
    notification?.close()
    notification = undefined
  }
  async function toggleNotifications() {
    if (notify) {
      notify = false
      closeNotification()
      return
    }
    try {
      notify = await Notification.requestPermission() === 'granted'
      if (!notify) actionNote = 'Notifications are off. Allow notifications in your browser settings to enable them.'
    } catch {
      actionNote = 'This browser cannot show desktop notifications.'
    }
  }
  function updateActivity(data: Snapshot) {
    const { total, hot, alerts } = activitySummary(data.Networks ?? [],networks)
    applyTheme(data.Theme)
    updateTab(total,hot,data.Theme)
    if (!hot) closeNotification()
    if (!notify || !alerts.length || (document.hasFocus() && !document.hidden)) return
    const alert = alerts[0]
    try {
      closeNotification()
      notification = new Notification(alert.private ? 'Irkki · Private message' : 'Irkki · Highlight',
        { body:alerts.length > 1 ? 'Activity in ' + alerts.length + ' buffers' : alert.label, tag:'irkki-activity' })
      notification.onclick = () => {
        if (stopped) return
        window.focus()
        const item = destinations.find(d => d.network === alert.network && d.buffer === alert.buffer)
        if (item && !document.querySelector('dialog[open]')) jump(item)
        closeNotification()
      }
    } catch {
      notify = false
      actionNote = 'Desktop notifications unavailable. Check your browser settings.'
    }
  }
  let status = $state('Connecting…')
  let menu = $state(false), people = $state(window.innerWidth > 920), search = $state(false), query = $state('')
  let log: HTMLElement, field = $state<HTMLInputElement>()
  let revision = $state(0), pending = false, busy = false, stopped = false
  let socket: WebSocket, retry: number, heartbeat: number
  let pinned = $state(true)
  let collapsed = $state.raw(new Set<number>())
  let settings: Settings
  let prefs = $state(preferences())
  $effect(() => {
    const json = JSON.stringify(prefs)
    tick().then(() => { if (pinned && log && !search) log.scrollTop = log.scrollHeight })
    try { localStorage.setItem('irkki.display',json) } catch { /* Storage is optional. */ }
  })
  let clock = $derived(new Intl.DateTimeFormat([], { hour:'2-digit', minute:'2-digit',
    second:prefs.timestamps === 'Seconds' ? '2-digit' : undefined, hourCycle:'h23' }))
  function color(nick: string) {
    let n = 0
    for (const c of nick) n = (n * 31 + c.charCodeAt(0)) >>> 0
    return 'c' + n % 6
  }
  let current = $derived(networks.find(n => n.ID === network))
  let channel = $derived(current?.Buffers?.find(b => b.ID === buffer))
  let members = $derived(channel?.Members ?? [])
  let highlights = $state(false)
  let mentions = $state.raw<Mention[]>([])
  let topicOpen = $state(false)
  let switcher: Switcher
  let destinations = $derived(networks.flatMap(n => (n.Buffers ?? []).map(b => ({
    network:n.ID, buffer:b.ID, label:(b.Private ? '@' : '') + (b.Label || b.Name),
    server:n.Name + (b.Server ? ' / ' + b.Server : ''), unread:count(b), highlights:b.Highlights
  }))))
  let totalHighlights = $derived(destinations.reduce((sum,d) => sum + d.highlights,0))
  let switchItems = $derived([...destinations, {network:0,buffer:0,label:'@ Highlights',server:'All networks',unread:totalHighlights,highlights:totalHighlights}])
  function jump(item: Destination) {
    const group = networks.find(n => n.ID === item.network)?.Buffers?.find(b => b.ID === item.buffer)?.Group
    if (collapsed.has(item.network)) toggleGroup(item.network)
    if (group && collapsed.has(group)) toggleGroup(group)
    closeDrawers()
    choose(item.network, item.buffer, true)
    tick().then(() => document.getElementById('message')?.focus())
  }
  let ignored = $state.raw(new Set<string>())
  function key(nick: string) { return network + '/' + channel?.Group + '/' + nick.toLowerCase() }
  function visible(l:Line) {
    return (prefs.events || !l.Membership) && !ignored.has(key(l.Nick ?? ''))
  }
  let transcript = $derived.by(() => {
    if (!highlights) return (channel?.Lines ?? []).filter(visible)
    const result:Line[] = []
    for (const {Network,Buffer,Line} of mentions) {
      const row = networks.find(n => n.ID === Network)
      const b = row?.Buffers?.find(b => b.ID === Buffer)
      if (!row || !b || ignored.has(Network + '/' + b.Group + '/' + (Line.Nick ?? '').toLowerCase())) continue
      result.push({...Line,Source:{network:Network,buffer:Buffer,label:row.Name + ' / ' + b.Name}})
    }
    return result
  })
  let lines = $derived(transcript.filter(l => l.Text.toLowerCase().includes(query.toLowerCase())))
  let groups = $derived(groupRows(lines, !!query))

  let unreadIndex = $derived.by(() => {
    const depth = channel?.UnreadDepth ?? 0
    if (search || !depth || !channel?.Lines) return -1
    const first = channel.Lines.slice(-depth).find(visible)
    if (!first) return -1
    // The marker belongs above the whole picture, even when it starts mid-art.
    return groups.findIndex(g => g.rows.includes(first))
  })
  function toggleGroup(id: number) {
    if (collapsed.has(id)) collapsed.delete(id)
    else collapsed.add(id)
    collapsed = new Set(collapsed)
  }
  function serverGroups(n: Network) {
    const groups = new Map<number, Channel[]>()
    for (const b of n.Buffers ?? []) {
      if (!groups.has(b.Group)) groups.set(b.Group, [])
      groups.get(b.Group)!.push(b)
    }
    return Array.from(groups.values())
  }
  function count(b: Channel) {
    return b.Muted ? b.Highlights : b.Unread
  }

  // The history window slides as new entries arrive. Anchor the first fully
  // visible message instead of keeping a pixel offset from a changing head.
  function readingPosition() {
    const top = log.getBoundingClientRect().top
    const items = log.getElementsByClassName('msg')
    for (let i = 0; i < items.length; i++) {
      const offset = items[i].getBoundingClientRect().top - top
      if (offset >= 0 && offset < log.clientHeight && groups[i]) {
        return { line: groups[i].first, offset }
      }
    }
  }

  function restorePosition(position: ReturnType<typeof readingPosition>) {
    if (!position) return
    const { line, offset } = position
    const index = groups.findIndex(g => g.first.At === line.At && g.first.Text === line.Text)
    const item = log.getElementsByClassName('msg')[index]
    if (item) log.scrollTop += item.getBoundingClientRect().top - log.getBoundingClientRect().top - offset
  }
  let beforeSearch: ReturnType<typeof readingPosition>

  type Draft = { history: History; text: string; error: string; confirm: number; uncertain: boolean }
  let drafts = $state<Record<number, Draft>>({})
  let draft = $derived(drafts[buffer])
  let sending = $state(false)
  // Reuse the saved prefix while the live window still starts at the same time.
  let archive: { target:number; count:number; before?:string; theme:string; lines:Line[]; more:boolean } | undefined
  let savedCount = $state(0), savedTarget = 0
  let limit = $state(100), expanding = $state(false)
  let writable = $derived(!!channel?.Target && status === 'Live')
  const deliveryWarning = 'Delivery uncertain. Check the channel before sending again.'

  const moderation = {op:'Grant operator status to', deop:'Remove operator status from',
    voice:'Give voice to', devoice:'Remove voice from', kick:'Kick'}
  type Mode = keyof typeof moderation
  type Operation = { Kind: 'join' | 'part' | 'query' | 'nick' | 'whois' | Mode; Network: number; Buffer: number; Target: number; Name: string }
  let dialog: HTMLDialogElement
  let operation = $state<Operation>()
  let contextLabel = $state('')
  let problem = $state('')
  let controlling = $state(false)
  let actionNote = $state('')
  let waitingFor: Operation | undefined

  let userDialog: HTMLDialogElement
  let selected = $state('')
  let selectedBuffer = $state(0), selectedTarget = $state(0)
  let info = $state<string[]>([])
  let sameTarget = $derived(buffer === selectedBuffer && channel?.Target === selectedTarget)
  let member = $derived(members.find(m => m.Nick === selected))
  let moderator = $derived(member && selected !== channel?.OwnNick &&
    members.some(m => m.Nick === channel?.OwnNick && /[~&@]/.test(m.Prefix)))
  function privateChat(name: string) {
    return current?.Buffers?.find(b => b.Private && b.Group === channel?.Group && (b.Label || b.Name).toLowerCase() === name.toLowerCase())
  }
  let nickAnchor: HTMLElement | undefined
  function positionUserMenu() {
    if (!userDialog?.open || !nickAnchor?.isConnected) return
    const row = nickAnchor.getBoundingClientRect()
    const { width, height } = userDialog.getBoundingClientRect()
    const gap = 6, edge = 8
    const left = row.left - gap - width
    const right = row.right + gap
    let x = left, y = row.top
    if (left < edge) {
      if (right + width <= window.innerWidth - edge) x = right
      else {
        x = row.left
        y = row.bottom + gap + height <= window.innerHeight - edge ? row.bottom + gap : row.top - gap - height
      }
    }
    userDialog.style.left = Math.max(edge,Math.min(x,window.innerWidth - width - edge)) + 'px'
    userDialog.style.top = Math.max(edge,Math.min(y,window.innerHeight - height - edge)) + 'px'
  }

  function showUser(name: string, anchor?: HTMLElement) {
    nickAnchor = anchor
    userDialog.classList.toggle('anchored',!!anchor)
    userDialog.style.removeProperty('left')
    userDialog.style.removeProperty('top')
    selected = name
    selectedBuffer = buffer
    selectedTarget = channel?.Target ?? 0
    info = []
    problem = ''
    userDialog.showModal()
    tick().then(positionUserMenu)
  }
  function mention() {
    if (!draft || !sameTarget || /[\s\p{Cc}]/u.test(selected) || selected.startsWith('/')) return
    draft.text = draft.text ? draft.text.trimEnd() + ' ' + selected + ' ' : selected + ': '
    draft.error = ''
    userDialog.close()
    closeDrawers()
    tick().then(() => document.getElementById('message')?.focus())
  }
  function toggleIgnore() {
    const id = key(selected)
    if (!ignored.delete(id)) ignored.add(id)
    ignored = new Set(ignored)
    userDialog.close()
  }
  function userAction(kind: Mode | 'whois' | 'query') {
    if (!sameTarget || !current || !channel) return
    if (kind === 'whois') {
      info = []
      return act({Kind:kind, Network:network, Buffer:buffer, Target:selectedTarget, Name:selected})
    }
    userDialog.close()
    const chat = privateChat(selected)
    if (kind === 'query' && chat) return choose(network, chat.ID, true)
    ask(kind,current,channel,selected)
  }

  async function ask(kind: Operation['Kind'], row: Network, source?: Channel, name = '') {
    operation = {Kind:kind, Network:row.ID, Buffer:source?.ID ?? 0,
      Target:source?.Target ?? row.JoinTarget, Name:name}
    contextLabel = source ? row.Name + ' / ' + source.Name : row.Name
    problem = ''
    await tick()
    dialog.showModal()
    dialog.querySelector('input')?.focus()
  }

  let picker = $state<HTMLInputElement>()
  type Selection = { dest:Target; name:string; label:string; file?:File; initial:string; before:string; after:string }
  let selection = $state.raw<Selection>()
  let validShare = $derived(writable && selection?.dest.Network === network &&
    selection?.dest.Buffer === buffer && selection?.dest.Target === channel?.Target)

  function reviewShare(initial:string, file?:File, input?:HTMLInputElement) {
    if (!channel || !draft || !writable || sending || controlling || selection) return
    if (file && (!file.size || file.size > 32 << 20)) {
      draft.error = 'Choose a nonempty file up to 32 MiB.'
      return
    }
    if (bytes(initial) > 1 << 20) {
      draft.error = 'Paste exceeds 1 MiB. Share a file instead.'
      return
    }
    selection = {
      dest:{ Network:network, Buffer:buffer, Target:channel.Target },
      name:channel.Name, label:(channel.Label || channel.Name) + ' · ' + current?.Name,
      initial, file, before:draft.text.slice(0,input?.selectionStart ?? draft.text.length),
      after:draft.text.slice(input?.selectionEnd ?? draft.text.length)
    }
  }

  function transfer(data:DataTransfer,input:HTMLInputElement,drop:boolean) {
    if (!draft || !channel || sending || controlling) return true
    if (data.files.length) {
      if (data.files.length !== 1) draft.error = 'Share one file at a time.'
      else reviewShare('',data.files[0])
      return true
    }
    const text = data.getData('text/plain')
    if (!text) return true
    const combined = input.value.slice(0,input.selectionStart!) + text + input.value.slice(input.selectionEnd!)
    if (!drop && !needsReview(text,combined,channel.Name)) return false
    reviewShare(text,undefined,input)
    return true
  }

  function insertShare(value:string) {
    if (!selection || !validShare || !draft) return false
    const {before,after} = selection
    const space = value.startsWith('https://') && before && !/\s$/.test(before) ? ' ' : ''
    const combined = literal(before + space + value + after)
    if (bytes(combined)>4096) return false
    draft.text = combined
    draft.error = ''
    draft.confirm = 0
    draft.uncertain = false
    return true
  }

  async function shareRequest(metadata:object, body?:Blob, signal?:AbortSignal) {
    if (!selection || !validShare || sending || controlling) throw Error('Conversation unavailable.')
    const {dest} = selection
    sending = true
    try {
      await reading
      if (stopped || !validShare || signal?.aborted) throw Error('Conversation unavailable.')
      if (!body) return await post('send',{...dest,...metadata})
      return await fetch('api/v1/upload',{
        method:'POST', signal, headers:{'X-Irkki-Session':session,'Idempotency-Key':crypto.randomUUID(),
          'Content-Type':'application/octet-stream'},
        body:new Blob([JSON.stringify({...dest,...metadata})+'\n',body])
      })
    } finally {
      sending = false
      if (readSelection) refresh()
    }
  }

  async function sendShared(line:string) {
    const res = await shareRequest({Text:line}).catch(() => { throw Error(deliveryWarning) })
    if (res.status === 401) return expired()
    if (res.status !== 204) throw Error(res.status >= 500 ? deliveryWarning : await res.text())
    refresh()
  }

  function post(path: string, data: object) {
    return fetch('api/v1/' + path, {
      method: 'POST', signal: AbortSignal.timeout(12000),
      headers: { 'Content-Type': 'application/json', 'X-Irkki-Session': session,
        'Idempotency-Key': crypto.randomUUID() },
      body: JSON.stringify(data)
    })
  }

  async function act(op: Operation, source?: Draft) {
    if (sending || controlling || status !== 'Live') return
    controlling = true
    problem = actionNote = ''
    const request = {...op}
    const input = source?.text
    try {
      await reading
      if (stopped) return
      const response = await post('action',request)
      if (response.status === 401) return expired()
      if (!response.ok) {
        problem = response.status === 409 && op.Kind === 'query'
          ? 'Could not open this query. Check membership and connection status. Protected chats stay in the terminal.'
          : await response.text()
        refresh()
        return
      }
      if (source && source.text === input) finish(source)
      if (op.Kind === 'whois') {
        info = await response.json()
        return
      }
      if (op.Kind === 'nick') actionNote = 'Requested nickname ' + op.Name + '.'
      dialog.close()
      closeDrawers()
      if (op.Kind === 'query' || op.Kind === 'join') {
        waitingFor = request
        if (op.Kind === 'join') actionNote = 'Requested ' + request.Name + '. Waiting for the server…'
        window.setTimeout(() => {
          if (waitingFor === request) {
            waitingFor = undefined
            actionNote = 'No conversation opened. Check the terminal for a server response.'
          }
        },15000)
      }
      refresh()
    } catch {
      problem = 'No confirmation received. Check the terminal before trying again.'
    } finally {
      if (!dialog.open && !userDialog.open && problem) actionNote = problem
      controlling = false
      if (readSelection) refresh()
    }
  }

  function finish(saved: Draft, privateMessage = false) {
    const history = saved.history
    const pending = privateMessage ? history.pending : remember(history, saved)
    history.index = history.sent.length
    history.pending = undefined
    saved.text = pending?.text ?? ''
    saved.error = ''
    saved.uncertain = false
    saved.confirm = 0
  }

  async function send(event: SubmitEvent) {
    event.preventDefault()
    if (!writable || sending || controlling || !channel || !draft?.text.trim()) return
    const saved = draft
    if (!current) return
    const cmd = parseCommand(saved.text)
    saved.error = ''
    if (cmd.kind === 'error') {
      saved.error = cmd.error
      return
    }
    let dest = channel, peer = ''
    const op = {Network:network, Buffer:buffer, Target:channel.Target}
    switch (cmd.kind) {
      case 'join':
        return act({...op, Kind:'join', Name:cmd.name, ...(current.JoinTarget ? {Buffer:0,Target:current.JoinTarget} : {})},saved)
      case 'part': {
        const part = cmd.name ? current.Buffers?.find(b => b.Group === channel?.Group &&
          (b.Label || b.Name).toLowerCase() === cmd.name.toLowerCase()) : channel
        if (!part?.Target || part.Private) {
          saved.error = 'Choose a joined channel on this server.'
          return
        }
        if (!window.confirm('Leave ' + part.Name + ' on ' + current.Name + ' in the browser and terminal?')) return
        return act({...op, Kind:'part', Name:'', Buffer:part.ID, Target:part.Target},saved)
      }
      case 'whois':
        showUser(cmd.name)
        return act({...op, Kind:'whois', Name:cmd.name},saved)
      case 'nick':
        return act({...op, Kind:'nick', Name:cmd.name},saved)
      case 'query': case 'msg': {
        const chat = privateChat(cmd.name)
        if (chat) {
          if (cmd.kind === 'query') {
            finish(saved)
            choose(network,chat.ID,true)
            return
          }
          dest = chat
        } else {
          const match = members.find(m => m.Nick.toLowerCase() === cmd.name.toLowerCase())
          if (!match || !current.CanQuery || match.Nick === channel.OwnNick) {
            saved.error = 'Choose another member of this channel or an open private chat on the same server.'
            return
          }
          peer = match.Nick
          if (saved.confirm !== channel.Target && !window.confirm('Open an unencrypted chat with ' + peer + ' on ' + (channel.Server || current.Name) +
            (cmd.kind === 'msg' ? ' and send this message' : '') + '? It will be visible in the terminal and all signed-in browsers.')) return
          if (cmd.kind === 'query') return act({...op, Kind:'query', Name:peer},saved)
        }
        break
      }
    }
    if (!('body' in cmd)) return
    const target = dest.Target
    if (!target) {
      saved.error = 'Conversation unavailable.'
      return
    }
    if (saved.confirm && saved.confirm !== target) {
      saved.confirm = 0
      saved.error = 'Channel changed. Check the destination before sending.'
      return
    }
    if (saved.uncertain && !window.confirm('The previous message may have arrived. Send it again?')) return
    const message = { Network: network, Buffer: dest.ID, Target: target, Text: cmd.body, Peer: peer, Action: cmd.kind === 'me',
      Confirmed: saved.confirm === target }
    sending = true
    try {
      await reading
      if (stopped) return
      const response = await post('send',message)
      if (response.status === 401) return expired()
      if (response.status === 204) {
        finish(saved,cmd.kind === 'msg')
        if (cmd.kind === 'msg') actionNote = 'Sent to ' + cmd.name + '.'
        if (buffer === message.Buffer) {
          pinned = true
          log.scrollTop = log.scrollHeight
        }
        refresh()
      } else {
        saved.confirm = response.status === 422 ? target : 0
        saved.uncertain = response.status >= 500
        saved.error = saved.uncertain ? deliveryWarning : await response.text()
        if (response.status === 409) refresh()
      }
    } catch {
      saved.uncertain = true
      saved.error = deliveryWarning
    } finally {
      sending = false
      if (readSelection) refresh()
    }
  }

  function older() {
    if (expanding || !channel) return
    readSelection = false
    expanding = true
    pinned = false
    if (channel.HasOlder && limit < 1000) limit += 100
    else {
      savedTarget = channel.Target
      savedCount = Math.min(2000,savedCount + 100)
      limit = 1000
    }
    refresh()
  }

  let lastActivity = 0
  function activity() {
    if (stopped || Date.now() - lastActivity < 60000) return
    lastActivity = Date.now()
    fetch('api/v1/activity', { method: 'POST' }).then(r => {
      if (r.status === 401) expired()
    }).catch(() => { lastActivity = 0 })
  }
  // Only a user selection arms a read. Wait for the chosen transcript, then
  // consume its cursor once. Refreshes, initial selection and reconnects
  // must never clear newer messages on their own.
  let readSelection = false
  let reading: Promise<void> | undefined

  async function markSelected(n: number, b: number, target: number) {
    try {
      const response = await post('action', {Kind:'read', Network:n, Buffer:b, Target:target, Name:''})
      if (response.status === 401) return expired()
      if (!response.ok && response.status !== 409 && buffer === b) actionNote = 'Could not update the read marker.'
    } catch {
      if (buffer === b) actionNote = 'Could not update the read marker.'
    } finally {
      reading = undefined
      if (!stopped) refresh()
    }
  }

  type Bookmark = {network:number; buffer:number; at?:string; offset?:number; size:number; saved:number; target:number; highlights:boolean}
  let restore:(Bookmark & {text?:string}) | undefined
  function saveLocation() {
    try {
      if (!prefs.remember || stopped || (!channel && !highlights)) return
      const position = search ? beforeSearch : pinned ? undefined : readingPosition()
      const mark:Bookmark = {network,buffer,at:position?.line.At,offset:position?.offset,
        size:limit,saved:savedCount,target:savedTarget,highlights}
      sessionStorage.setItem('irkki.position.'+session, JSON.stringify(mark))
    } catch { /* Storage is optional. */ }
  }
  function resume() {
    try {
      const key = 'irkki.position.'+session
      const raw = sessionStorage.getItem(key)
      sessionStorage.removeItem(key)
      if (!raw || !prefs.remember) return false
      const mark:Bookmark = JSON.parse(raw)
      const dest = destinations.find(d => d.network === mark.network && d.buffer === mark.buffer)
      if (!dest && !mark.highlights) return false
      choose(mark.highlights ? 0 : mark.network,mark.highlights ? 0 : mark.buffer)
      if (mark.at && Number.isFinite(mark.offset)) {
        restore = mark
        limit = Number.isInteger(mark.size) ? Math.min(1000,Math.max(100,mark.size)) : 100
        if (Number.isSafeInteger(mark.target) && mark.target > 0 && Number.isInteger(mark.saved) && mark.saved > 0) {
          savedTarget = mark.target
          savedCount = Math.min(mark.saved,2000)
        }
      }
      return true
    } catch { return false }
  }
  function openSource(line:Line) {
    if (!line.Source) return
    const {network,buffer} = line.Source
    choose(network,buffer)
    limit = 1000
    restore = {network,buffer,at:line.At,text:line.Text,offset:log.clientHeight/3,size:limit,saved:0,target:0,highlights:false}
    refresh()
  }
  function choose(n: number, b: number, clicked = false) {
    restore = undefined
    highlights = b === 0
    topicOpen = false
    mentions = []
    beforeSearch = undefined
    readSelection = clicked
    waitingFor = undefined
    actionNote = ''
    network = n
    buffer = b
    limit = 100
    archive = undefined
    savedCount = savedTarget = 0
    expanding = false
    drafts[b] ??= {history:{sent:[],index:0}, text:'', error:'', confirm:0, uncertain:false}
    menu = search = false
    query = ''
    pinned = true
    refresh()
  }
  function closeDrawers() {
    menu = false
    if (window.innerWidth <= 920) people = false
  }
  async function toggleSearch() {
    readSelection = false
    if (!search && !pinned) beforeSearch = readingPosition()
    search = !search
    query = ''
    await tick()
    if (search) field?.focus()
    else {
      if (pinned) log.scrollTop = log.scrollHeight
      else restorePosition(beforeSearch)
      beforeSearch = undefined
    }
  }
  function end() {
    beforeSearch = undefined
    stopped = true
    mentions = []
    closeNotification()
    clearTimeout(retry)
    clearTimeout(heartbeat)
    socket?.close()
    archive = undefined
    selection = undefined
    drafts = {}
    networks = []
  }
  function expired() {
    end()
    location.replace('/')
  }
  async function refresh() {
    pending = true
    if (busy || stopped) return
    busy = true
    try {
      while (pending && !stopped) {
        pending = false
        const n = network, b = buffer, size = limit, savedSize = savedCount
        const showingHighlights = highlights
        const cached = archive && archive.target === savedTarget && archive.count === savedSize ? archive : undefined
        const params = highlights ? '?highlights=1' : b ? '?network=' + n + '&buffer=' + b + '&limit=' + size +
          (savedSize && !cached ? '&saved=' + savedSize + '&target=' + savedTarget : '') : ''
        const response = await fetch('api/v1/state' + params, {cache:'no-store', signal: AbortSignal.timeout(10000)})
        if (response.status === 401) return expired()
        if (!response.ok) throw Error()
        if (response.headers.get('X-Irkki-Session') !== session) return expired()
        const data: Snapshot = await response.json()
        if (stopped || showingHighlights !== highlights || n !== network || b !== buffer || size !== limit || savedSize !== savedCount) continue
        const selected = data.Networks?.find(row => row.ID === n)?.Buffers?.find(item => item.ID === b)
        if (savedSize && selected && selected.Target === savedTarget && !selected.HistoryError) {
          const theme = JSON.stringify(data.Theme)
          if (cached) {
            if (cached.before !== selected.Lines?.[0]?.At || cached.theme !== theme || !selected.HasSaved) {
              archive = undefined
              pending = true
              continue
            }
            selected.Lines = cached.lines.concat(selected.Lines ?? [])
            selected.HasSaved = cached.more
          } else {
            const count = selected.SavedLines ?? 0
            archive = {target:savedTarget,count:savedSize,before:selected.Lines?.[count]?.At,theme,
              lines:selected.Lines?.slice(0,count) ?? [],more:selected.HasSaved}
          }
        } else archive = undefined
        const loadingOlder = expanding
        const height = log.scrollHeight, top = log.scrollTop
        const position = !pinned && !search && !readSelection && !loadingOlder ? readingPosition() : undefined
        expanding = false
        updateActivity(data)
        revision = data.Revision
        networks = data.Networks ?? []
        mentions = data.Mentions ?? []
        if (savedTarget && channel?.Target !== savedTarget) savedCount = savedTarget = 0
        if (channel?.HistoryError) {
          savedCount = savedTarget = 0
          actionNote = 'Could not load saved history. Try again.'
        } else if (loadingOlder && savedSize && channel?.Target === savedTarget && !archive?.lines.length) {
          actionNote = 'No saved messages for this channel.'
        }
        if (waitingFor) {
          const wanted = waitingFor
          const row = networks.find(row => row.ID === wanted.Network)
          const base = row?.Buffers?.find(b => b.ID === wanted.Buffer)
          const match = row?.Buffers?.find(item => item.Private === (wanted.Kind === 'query') &&
            item.Group === (base?.Group ?? 0) && (item.Label || item.Name).toLowerCase() === wanted.Name.toLowerCase())
          if (match) {
            choose(wanted.Network, match.ID)
            continue
          }
        }
        const first = networks.find(row => row.Buffers?.length)
        if (!b && !highlights && first) {
          if (resume()) continue
          choose(first.ID, first.Buffers![0].ID)
          continue
        }
        const follow = pinned && !search
        await tick()
        if (restore && restore.buffer === buffer && restore.network === network) {
          const mark = restore
          restore = undefined
          const index = groups.findIndex(g => g.rows.some(row => row.At === mark.at && (!mark.text || mark.text === row.Text)))
          const item = log.getElementsByClassName('msg')[index]
          if (item) {
            log.scrollTop += item.getBoundingClientRect().top - log.getBoundingClientRect().top - (mark.offset ?? 0)
            pinned = log.scrollHeight - log.clientHeight - log.scrollTop <= 2
          } else log.scrollTop = log.scrollHeight
        }
        else if (loadingOlder) log.scrollTop = top + Math.max(0, log.scrollHeight - height)
        else if (follow && log) log.scrollTop = log.scrollHeight
        else restorePosition(position)
        if (readSelection && n === network && b === buffer && !reading && !sending && !controlling) {
          readSelection = false
          if (channel?.ReadTarget && follow && document.hasFocus() && !document.hidden &&
              log.scrollHeight - log.clientHeight - log.scrollTop <= 2) {
            reading = markSelected(n, b, channel.ReadTarget)
          }
        }
        status = socket?.readyState === WebSocket.OPEN ? 'Live' : 'Reconnecting…'
      }
    } catch {
      beforeSearch = undefined
      readSelection = expanding = false
      status = 'Reconnecting…'
      networks = []
      revision = 0
      if (!stopped) window.setTimeout(refresh, 3000)
    } finally { busy = false }
  }
  function connect() {
    if (stopped) return
    const url = new URL('api/v1/live', location.href)
    url.protocol = location.protocol === 'https:' ? 'wss:' : 'ws:'
    socket = new WebSocket(url)
    socket.onmessage = event => {
      clearTimeout(heartbeat)
      heartbeat = window.setTimeout(() => socket.close(), 35000)
      status = 'Live'
      if (Number(event.data) !== revision) refresh()
    }
    socket.onclose = () => {
      if (stopped) return
      readSelection = false
      status = 'Reconnecting…'
      clearTimeout(heartbeat)
      networks = []
      revision = 0
      refresh()
      retry = window.setTimeout(connect, 3000)
    }
  }
  onMount(() => {
    // WHOIS responses and changes in available actions can resize the menu.
    const layout = new ResizeObserver(() => {
      if (pinned && !search && !restore) log.scrollTop = log.scrollHeight
    })
    layout.observe(log)
    const observer = new ResizeObserver(positionUserMenu)
    observer.observe(userDialog)
    window.addEventListener('resize',positionUserMenu)
    return () => {
      layout.disconnect()
      observer.disconnect()
      window.removeEventListener('resize',positionUserMenu)
    }
  })
  onMount(() => {
    connect()
    refresh()
    return end
  })
</script>

<svelte:window onfocus={closeNotification} onpointerdown={activity} onwheel={activity} onkeydown={e => {
  activity()
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault()
    if (!document.querySelector('dialog[open]')) switcher.open()
  }
  if (document.querySelector('dialog[open]')) return
  if (e.altKey && !e.ctrlKey && !e.metaKey && !e.isComposing && ['ArrowLeft','ArrowRight'].includes(e.key)) {
    e.preventDefault()
    const item = adjacent(destinations,buffer,e.key === 'ArrowRight' ? 1 : -1,e.shiftKey)
    if (item) jump(item)
    else if (e.shiftKey) actionNote = 'No other unread buffers.'
  }
  if (e.key === 'Escape') { closeDrawers(); topicOpen=false; if (search) toggleSearch() }
}} onpagehide={() => { saveLocation(); end() }} onpageshow={e => { if (e.persisted) location.reload() }}
onresize={() => { people = window.innerWidth > 920; menu = false }} />

{#if menu || (people && !highlights && !channel?.Private)}
  <button class="veil" aria-label="Close panel" onclick={closeDrawers}></button>
{/if}
{#if selection}
  <Sharing file={selection.file} initial={selection.initial} target={selection.name} label={selection.label}
    valid={validShare} upload={shareRequest} send={sendShared} insert={insertShare} {expired}
    close={() => { selection = undefined; tick().then(() => document.getElementById('message')?.focus()) }} />
{/if}
<aside style:--buffers={prefs.buffers + 'px'} id="left" class={{open:menu}}>
  <Divider left bind:width={prefs.buffers} />
  <header id="brand">
    <svg viewBox="0 0 24 24"><path d="M5 3h14q3 0 3 3v10q0 3-3 3h-9l-6 3v-3q-2 0-2-3V6q0-3 3-3Z M6 8l3 3-3 3m6 0h5"/></svg>
    irkki
    <button class="switch" aria-label="Switch buffer" title="Switch buffer (Ctrl+K)" onclick={() => switcher.open()}>
      <svg viewBox="0 0 24 24"><circle cx="10" cy="10" r="7"/><path d="M15 15l6 6"/></svg>
    </button>
    <small class="push" role="status"><i class={{away:status !== 'Live'}}></i>{status}</small>
  </header>
  <nav aria-label="Networks">
    {#snippet badge(buffers: Channel[])}
      {const total = $derived(buffers.reduce((sum,b) => sum + count(b), 0))}
      {const hot = $derived(buffers.some(b => b.Highlights > 0))}
      {#if total || hot}<b class={{count:true, hot}}>{total}{hot ? '!' : ''}</b>{/if}
    {/snippet}
    <button class={{highlights:true,active:highlights}} aria-current={highlights ? 'page' : undefined}
      onclick={() => { closeDrawers(); choose(0,0) }}>
      <span class="label">@ Highlights</span>
      {#if totalHighlights}<b class="count hot">{totalHighlights}!</b>{/if}
    </button>
    {#each networks as n (n.ID)}
      <div class="network-row">
        <button class="network" aria-expanded={!collapsed.has(n.ID)} onclick={() => toggleGroup(n.ID)}>
          <span class="label">{n.Name}</span>
          {#if !n.Connected}<small>offline</small>{/if}
          {#if collapsed.has(n.ID)}{@render badge(n.Buffers ?? [])}{/if}
        </button>
        {#if n.JoinTarget}
          <button class="add" title="Join channel" aria-label={'Join channel on ' + n.Name} onclick={() => ask('join',n,undefined,'#')}>+</button>
        {/if}
      </div>
      {#if !collapsed.has(n.ID)}
        {#each serverGroups(n) as list (list[0].Group)}
          {const group = $derived(list[0].Group)}
          {#if group}
            <button class="network server" aria-expanded={!collapsed.has(group)} onclick={() => toggleGroup(group)}>
              <span class="label">{list[0].Server}</span>
              {#if collapsed.has(group)}{@render badge(list)}{/if}
            </button>
          {/if}
          {#if !collapsed.has(group)}
            {#each list as b (b.ID)}
              <button class={{channel:true, nested:!!group, active:buffer === b.ID, flagged:b.Highlights > 0, muted:b.Muted}}
                aria-current={buffer === b.ID ? 'page' : undefined} title={b.Name + (b.Muted ? ' · muted' : '')}
                onclick={() => choose(n.ID,b.ID,true)}>
                <span class="label">{b.Label || b.Name}{b.Muted ? ' · muted' : ''}</span>
                {@render badge([b])}
              </button>
            {/each}
          {/if}
        {:else}
          <small class="empty">{n.Connected ? 'No visible channels' : 'Offline'}</small>
        {/each}
      {/if}
    {/each}
  </nav>
  <footer>
    <div title={'Browser session ' + session}><small>Session</small><code>{session}</code></div>
    <button class="push" aria-label="Web settings" title="Web settings" onclick={() => settings.open()}>
      <svg viewBox="0 0 24 24"><path d="M3 6h4m4 0h10M3 12h10m4 0h4M3 18h4m4 0h10"/><circle cx="9" cy="6" r="2"/><circle cx="15" cy="12" r="2"/><circle cx="9" cy="18" r="2"/></svg>
    </button>
    {#if supportsAlerts}
      <button class="bell" title={notify ? 'Disable notifications' : 'Enable highlight and private message notifications'}
        aria-label="Desktop notifications" aria-pressed={notify} onclick={toggleNotifications}>
        <svg viewBox="0 0 24 24"><path d="M5 10a7 7 0 0 1 14 0v4l2 3H3l2-3zM10 21h4"/></svg>
      </button>
    {/if}
    <form class={{push:!supportsAlerts}} method="post" action="logout" onsubmit={end}>
      <button title="Sign out" aria-label="Sign out">
        <svg viewBox="0 0 24 24"><path d="M10 4H4v16h6M9 12h12m-5-5 5 5-5 5"/></svg>
      </button>
    </form>
  </footer>
</aside>
<main>
  <header>
    <button id="menu" aria-label="Networks" onclick={() => { menu = true; people = false }}>
      <svg viewBox="0 0 24 24"><path d="M3 5h18M3 12h18M3 19h18"/></svg>
    </button>
    <strong>{channel?.Private ? '@' : ''}{highlights ? 'Highlights' : channel?.Name ?? 'Channels'}</strong>
    {#if channel?.Topic}<button id="topic" aria-label="Channel topic" aria-expanded={topicOpen} title={channel.Topic} onclick={() => topicOpen=!topicOpen}>
      <span>{channel.Topic}</span>
    </button>{/if}
    <button class="push" title="Search messages" aria-label="Search messages" aria-pressed={search} onclick={toggleSearch}>
      <svg viewBox="0 0 24 24"><path d="M18 10.5a7.5 7.5 0 1 1-15 0 7.5 7.5 0 0 1 15 0M16 16l5 5"/></svg>
    </button>
    {#if !highlights && !channel?.Private}
    <button title="Members" aria-label="Members" aria-pressed={people} onclick={() => people = !people}>
      <svg viewBox="0 0 24 24"><path d="M15 20v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2M12 7a3.5 3.5 0 1 1-7 0 3.5 3.5 0 1 1 7 0M16 4q6 3 0 6M18 14q4 1 4 6"/></svg>
    </button>
    {/if}
    {#if current && channel && writable && !channel.Private}
      {#if !current.JoinTarget}
        <button title="Join channel" aria-label="Join channel" onclick={() => current && ask('join',current,channel,'#')}>+</button>
      {/if}
      <button title="Leave channel" aria-label="Leave channel" onclick={() => current && ask('part',current,channel)}>
        <svg viewBox="0 0 24 24"><path d="M5 5l14 14M19 5L5 19"/></svg>
      </button>
    {/if}
  </header>
  {#if topicOpen && channel?.Topic}
    <div class="expanded-topic body">
      {#each fragments(channel.Topic) as part}{#if part.href}<a href={part.href} target="_blank" rel="noopener noreferrer">{part.Text}</a>{:else}{part.Text}{/if}{/each}
    </div>
  {/if}
  {#if actionNote}
    <div class="note" role="status">{actionNote}<button aria-label="Dismiss" onclick={() => { actionNote = ''; waitingFor = undefined }}>×</button></div>
  {/if}
  {#if search}
    <div id="search"><input bind:this={field} bind:value={query} type="search" placeholder="Search recent messages" aria-label="Search recent messages">
      <small>{lines.length} matches</small><button onclick={toggleSearch}>Close</button></div>
  {/if}
  <section id="log" data-density={prefs.density} data-time={prefs.timestamps} style:--font={prefs.font + 'px'} aria-label="Messages" bind:this={log} onscroll={() => {
    if (!search) pinned = log.scrollHeight - log.clientHeight - log.scrollTop <= 2
  }}>
    {#if channel && ((channel.HasOlder && limit < 1000) || (channel.HasSaved && savedCount < 2000))}
      <button class="older" disabled={expanding} onclick={older}>{expanding ? 'Loading…' : 'Load older messages'}</button>
    {/if}
    {#each groups as group, i}
      {const nick = $derived(group.first.Nick ?? '')}
      {#if !i || group.date !== groups[i-1].date}
        <div class="date">{group.date}</div>
      {/if}
      {#if i === unreadIndex}
        <div id="unread" role="separator" aria-label="Unread messages">New messages</div>
      {/if}
      <div class={{msg:true,mention:group.highlight,event:!nick, mode:group.first.Mode}}>
        {#if prefs.timestamps !== 'Off'}<time title={group.time.toLocaleString()}>{clock.format(group.time)}</time>{/if}
        {#if group.first.Source}
          <b class={'nick '+color(nick)}>{nick || '·'}</b>
        {:else if nick}
          <button class={'nick ' + color(nick)} title={nick} aria-haspopup="dialog" onclick={e => showUser(nick,e.currentTarget)}
            oncontextmenu={e => { e.preventDefault(); showUser(nick,e.currentTarget) }}>{nick}</button>
        {:else}<b class="nick">{group.first.Mode ? '--' : '·'}</b>{/if}
        {#if group.first.Source}
          <button class="source" onclick={() => openSource(group.first)}>{group.first.Source.label}</button>
        {/if}
        {#if group.art}
          <div class="body art">
            {#each group.rows as row}
              <div class="row">{#each cells(row) as piece}
                <span class={{painted:piece.painted, bold:piece.run.Bold, italic:piece.run.Italic,
                  underline:piece.run.Underline, strike:piece.run.Strike}}
                  style:width={'calc(var(--cell) * ' + piece.width + ')'}
                  style:--ink-cell={piece.run.ArtFG ?? piece.run.FG ?? 'var(--ink)'}
                  style:background={piece.background}
                >{piece.text}</span>
              {/each}</div>
            {/each}
          </div>
        {:else}
          <div class="body">{#each fragments(body(group.first),group.first.Runs) as run}{#if run.href}<a
            href={run.href} target="_blank" rel="noopener noreferrer"
          >{run.Text}</a>{#if prefs.previews && previewable(run.href)}{#key run.href}<Preview href={run.href} />{/key}{/if}{:else}<span
            style:color={run.FG} style:background-color={run.BG}
            class={{bold:run.Bold, italic:run.Italic, underline:run.Underline, strike:run.Strike}}
          >{run.Text}</span>{/if}{/each}</div>
        {/if}
      </div>
    {:else}
      <div class="notice">
        {#if !revision}{status}
        {:else if query}No matching messages
        {:else if highlights}No recent highlights.
        {:else if channel}No recent messages in this conversation.
        {:else if networks.some(n => n.Buffers?.length)}Select a channel to read its messages.
        {:else}Join a channel from the network list or your Irkki terminal.{/if}
      </div>
    {/each}
  </section>
  {#if channel && !search && !pinned}
    <button class="latest" onclick={() => { pinned = true; log.scrollTop = log.scrollHeight }}>Latest ↓</button>
  {/if}
  {#if prefs.typing && channel?.Typing}<small class="typing" role="status">{channel.Typing}</small>{/if}
  {#if writable && draft && channel}
    {#if draft.error}<p class="feedback" role="alert">{draft.error}</p>{/if}
    <form class="composer" onsubmit={send}>
      {#key buffer}
        <MessageInput {transfer} bind:draft={drafts[buffer]} {members} sending={sending || controlling} nick={channel.OwnNick} name={channel.Label || channel.Name} />
      {/key}
      <input hidden type="file" bind:this={picker} onchange={() => {
        const file = picker!.files?.[0]
        picker!.value = ''
        if (file) reviewShare('',file)
      }}>
      <button type="button" aria-label="Share file" title="Share file" disabled={sending || controlling} onclick={() => picker?.click()}>
        <svg viewBox="0 0 24 24"><path d="M21 11.5l-8.8 8.8a6 6 0 0 1-8.5-8.5l9-9a4 4 0 0 1 5.7 5.7l-9 9a2 2 0 0 1-2.8-2.8L15 6.3"/></svg>
      </button>
      <button class="send" disabled={sending || controlling || !draft.text.trim()} aria-label={draft.confirm ? 'Confirm send' : 'Send'}>
        {#if sending}Sending…
        {:else if draft.confirm}Confirm
        {:else}<svg viewBox="0 0 24 24"><path d="M21 3L3 10l8 3 3 8zM11 13L21 3"/></svg>{/if}
      </button>
    </form>
  {:else}
    <footer>
      <small>{status !== 'Live' ? status : current && !current.Connected ? 'Network offline' : 'Read only'}</small>
      {#if channel}<small class="push">{lines.length} messages</small>{/if}
    </footer>
  {/if}
</main>
{#if people && !highlights && !channel?.Private}
  <aside id="right" style:--members={prefs.members + 'px'}>
    <Divider bind:width={prefs.members} />
    <header>Members <small>{members.length}</small><button class="push" aria-label="Close members" onclick={() => people = false}>×</button></header>
    <section id="roster">
      {#each members as m}
        <button class={{ignored:ignored.has(key(m.Nick)),absent:m.Away}} title={m.Nick+(m.Away ? ' · Away' : '')} aria-label={m.Nick+(m.Away ? ' (away)' : '')} aria-haspopup="dialog" onclick={e => showUser(m.Nick,e.currentTarget)}
          oncontextmenu={e => { e.preventDefault(); showUser(m.Nick,e.currentTarget) }}>
          <b class={color(m.Nick)}>{m.Prefix}</b><span class={color(m.Nick)}>{m.Nick}</span>
        </button>
      {:else}<small>No members listed</small>{/each}
    </section>
  </aside>
{/if}

<dialog bind:this={dialog} aria-labelledby="operation-title" oncancel={e => { if (controlling) e.preventDefault() }}>
  {#if operation}
    <form onsubmit={e => { e.preventDefault(); if (operation) act(operation) }}>
      <h2 id="operation-title">{operation.Kind === 'join' ? 'Join channel' : operation.Kind === 'part' ? 'Leave channel?' : (operation.Kind === 'query' ? 'Message' : moderation[operation.Kind as Mode]) + ' ' + operation.Name + '?'}</h2>
      <p>{contextLabel}</p>
      {#if operation.Kind === 'join'}
        <label>Channel name<input required maxlength="64" autocomplete="off" placeholder="#channel" bind:value={operation.Name}></label>
      {:else if operation.Kind === 'part'}
        <p>This also leaves the channel in your terminal.</p>
      {:else if operation.Kind === 'query'}
        <p>New messages will be visible in your terminal and all signed-in browsers. Treat this chat as unencrypted.</p>
      {/if}
      {#if problem}<p role="alert">{problem}</p>{/if}
      <div class="choices">
        <button type="button" disabled={controlling} onclick={() => dialog.close()}>Cancel</button>
        <button class="accept" disabled={controlling || sending || status !== 'Live'}>
          {operation.Kind === 'join' ? 'Join' : operation.Kind === 'part' ? 'Leave' : operation.Kind === 'query' ? 'Open chat' : 'Confirm'}
        </button>
      </div>
    </form>
  {/if}
</dialog>

<Settings bind:this={settings} bind:prefs {notify} toggle={toggleNotifications} supported={supportsAlerts} />
<Switcher bind:this={switcher} items={switchItems} current={buffer} select={jump} />

<dialog class="person" bind:this={userDialog} closedby="any" onclose={() => nickAnchor = undefined} aria-label="Nickname actions" oncancel={e => { if (controlling) e.preventDefault() }}>
  <header>{selected}<button class="push" aria-label="Close nickname actions" disabled={controlling} onclick={() => userDialog.close()}>×</button></header>
  {#if sameTarget}
    <small>{current?.Name} / {channel?.Name}{member?.Away ? ' · Away' : ''}</small>
    {#if controlling}<p role="status">Waiting for reply…</p>
    {:else}
      {#if info.length}<pre>{info.join('\n')}</pre>{/if}
      {#if problem}<p role="alert">{problem}</p>{/if}
      <div class="actions">
        {#if writable && !sending}
          <button disabled={!!draft?.confirm || draft?.uncertain} onclick={mention}>Mention</button>
          <button onclick={() => userAction('whois')}>WHOIS</button>
          {#if !channel?.Private && selected !== channel?.OwnNick && (privateChat(selected) || (current?.CanQuery && member))}
            <button onclick={() => userAction('query')}>Message</button>
          {/if}
        {/if}
        {#if selected !== channel?.OwnNick && !channel?.Private}
          <button onclick={toggleIgnore}>{ignored.has(key(selected)) ? 'Unignore' : 'Ignore'} in this tab</button>
        {/if}
      </div>
      {#if moderator && writable && !sending && member}
        <div class="actions modes">
          {#each [member.Prefix?.includes('@') ? 'deop' : 'op', member.Prefix?.includes('+') ? 'devoice' : 'voice', 'kick'] as mode}
            <button onclick={() => userAction(mode as Mode)}>{mode}</button>
          {/each}
        </div>
      {/if}
    {/if}
  {:else}<p>Buffer changed. Select the nickname again.</p>{/if}
</dialog>
