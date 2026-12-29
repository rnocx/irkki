<script lang="ts">
  import { onMount } from 'svelte'
  import { review, expiries, type Service } from './sharing'

  let { file, initial, target, label, valid, upload, send, insert, close, expired }: {
    file?:File; initial:string; target:string; label:string; valid:boolean
    upload:(metadata:object,body:Blob, signal:AbortSignal)=>Promise<Response>
    send:(line:string)=>Promise<void>
    insert:(text:string)=>boolean
    close:()=>void
    expired:()=>void
  } = $props()

  let dialog: HTMLDialogElement
  let text = $state('')
  let paste = $derived(review(text,target))
  let service = $state<Service>('Jirafeau')
  let expiry = $state('day'), password = $state(''), burn = $state(false)
  let hosts = $state<Record<string,string>>({})
  let ready = $state(false)
  let mode = $state<'review'|'upload'|'result'>('review')
  let link = $state(''), copied = $state(false)
  let error = $state(''), progress = $state('')
  let stopped = $state(false), partial = $state(false)
  const controller = new AbortController()

  function choose(value:Service) {
    service = value
    expiry = value === 'Jirafeau' ? 'day' : value === 'Litterbox' ? '24h' : '1day'
    password = ''
    burn = false
  }

  onMount(() => {
    text = initial
    if (file) mode = 'upload'
    dialog.showModal()
    fetch('api/v1/sharing',{signal:controller.signal}).then(async res => {
      if (res.status === 401) return expired()
      if (!res.ok) throw Error()
      const config = await res.json()
      hosts = config.Hosts
      choose(config.Default)
      ready = true
    }).catch(() => error = 'Upload settings unavailable.')
    return () => { stopped = true; controller.abort(); dialog.close() }
  })

  function cancel() {
    if (!progress) return close()
    stopped = true
    controller.abort()
  }

  function draft(value:string) {
    if (insert(value)) close()
    else error = 'The combined draft exceeds 4096 bytes. Shorten it or copy the link.'
  }

  async function post(lines:string[]) {
    if (progress || !valid || partial) return
    error = ''
    let sent = 0
    try {
      for (const line of lines) {
        if (sent && !stopped) {
          progress = sent + ' of ' + lines.length + ' sent'
          await new Promise<void>(resolve => {
            const done = () => {
              clearTimeout(timer)
              controller.signal.removeEventListener('abort',done)
              resolve()
            }
            const timer = setTimeout(done,2000)
            controller.signal.addEventListener('abort',done)
          })
        }
        if (stopped || !valid) break
        progress = 'Sending ' + (sent+1) + ' of ' + lines.length
        await send(line)
        sent++
      }
      if (sent === lines.length) return close()
      error = 'Stopped after ' + sent + ' of ' + lines.length + ' messages.'
    } catch (e) {
      error = sent + ' sent. ' + (e instanceof Error ? e.message : 'Check the conversation before retrying.')
    } finally {
      partial = true
      progress = ''
    }
  }

  async function create() {
    if (progress || !valid || !hosts[service]) return
    error = ''
    progress = 'Uploading…'
    const encrypted = service === 'PrivateBin'
    const metadata = { Service:service, Expiry:expiry, Burn:burn, Password:password,
      Name:encrypted ? '' : file?.name ?? 'paste.txt' }
    password = ''
    try {
      const res = await upload(metadata,file ?? new Blob([text]),controller.signal)
      if (res.status === 401) return expired()
      if (!res.ok) {
        error = await res.text()
        return
      }
      link = (await res.json()).URL
      mode = 'result'
    } catch {
      error = 'Upload interrupted. The service may have received it.'
    } finally {
      progress = ''
    }
  }

  async function copy() {
    try {
      await navigator.clipboard.writeText(link)
      copied = true
    } catch { error = 'Select the link and copy it manually.' }
  }
</script>

<dialog bind:this={dialog} aria-labelledby="share-title" oncancel={e => { e.preventDefault(); cancel() }}>
  <h2 id="share-title">{mode === 'review' ? 'Review paste' : mode === 'upload' ? 'Share with a link' : 'Link ready'}</h2>
  <p>{label}</p>
  {#if mode === 'review'}
    <textarea aria-label="Paste text" bind:value={text} readonly={!!progress || partial} spellcheck="false"></textarea>
    {#if paste.error}<p role="alert">{paste.error}</p>
    {:else if paste.warning}<p>{paste.warning}</p>
    {:else if paste.lines}
      <p>{paste.lines.length} message{paste.lines.length === 1 ? '' : 's'} · Blank lines skipped · Slash commands quoted with &gt;</p>
      {#if paste.lines.length > 1}<p>Messages go out two seconds apart. {paste.lines.length > 7 ? 'Consider a PrivateBin link for long pastes.' : ''}</p>{/if}
      <details><summary>Preview outgoing messages</summary>
        {#each paste.lines as line}<pre>{line}</pre>{/each}
      </details>
    {/if}
    {#if !progress && !partial && !paste.error && valid}
      <div class="actions">
        {#if paste.lines}<button onclick={() => post(paste.lines!)}>Send {paste.lines.length === 1 ? 'message' : paste.lines.length + ' messages'}</button>{/if}
        <button onclick={() => draft(paste.draft!)}>Insert as one line</button>
        <button disabled={!ready} onclick={() => { if (hosts.PrivateBin) choose('PrivateBin'); mode='upload'; error='' }}>Share as link…</button>
      </div>
    {/if}
  {:else if mode === 'upload'}
    <strong>{file?.name ?? (service === 'PrivateBin' ? 'Encrypted paste' : 'paste.txt')} · {(file ?? new Blob([text])).size.toLocaleString()} bytes</strong>
    <fieldset disabled={!!progress || !ready}>
      <label>Service
        <select value={service} onchange={e => choose(e.currentTarget.value as Service)}>
          {#each Object.keys(expiries) as name}
            {#if !file || name !== 'PrivateBin'}<option value={name}>{name}</option>{/if}
          {/each}
        </select>
      </label>
      <label>Expires in
        <select bind:value={expiry}>
          {#each Object.entries(expiries[service]) as [id,title]}<option value={id}>{title}</option>{/each}
        </select>
      </label>
      {#if service === 'PrivateBin'}
        <label><input type="checkbox" bind:checked={burn}> Burn after reading</label>
      {:else if service === 'Jirafeau'}
        <label>Upload password (optional)<input type="password" autocomplete="off" bind:value={password}></label>
      {/if}
    </fieldset>
    <p>{service === 'PrivateBin' ? 'Irkki encrypts the text on the terminal host before sending it to' : 'The file is shared without encryption at'} <strong>{hosts[service] ?? 'unavailable service'}</strong>. Anyone with the link can read it.</p>
    <p>Uploading won’t post anything to chat.</p>
    {#if !progress}
      <div class="actions">
        {#if !file && !stopped}<button onclick={() => {mode='review'; password=''; error=''}}>Back</button>{/if}
        <button disabled={!valid || !hosts[service] || stopped} onclick={create}>Upload</button>
      </div>
    {/if}
  {:else}
    <input aria-label="Share link" readonly value={link} onclick={e => e.currentTarget.select()}>
    <div class="actions">
      <button onclick={copy}>{copied ? 'Copied' : 'Copy link'}</button>
      <button disabled={!valid || !!progress} onclick={() => draft(link)}>Insert link</button>
      <button disabled={!valid || !!progress || partial} onclick={() => post([link])}>Post link</button>
    </div>
  {/if}
  {#if !valid}<p role="alert">Conversation changed or offline.</p>{/if}
  {#if error}<p role="alert">{error}</p>{/if}
  {#if progress}<p role="status">{stopped ? 'Stopping…' : progress}</p>{/if}
  <button class="push" onclick={cancel}>{progress ? 'Stop' : mode === 'result' || partial ? 'Close' : 'Cancel'}</button>
</dialog>

<style>
  dialog { width:min(510px,94vw); max-height:90dvh }
  textarea, select, input:not([type=checkbox]) { color:var(--ink); background:var(--side); border:1px solid var(--line); padding:7px; border-radius:5px }
  textarea { width:100%; min-height:8rem; height:24dvh; resize:vertical; font:13px/1.3 monospace }
  fieldset { display:flex; flex-wrap:wrap; gap:12px; padding:0; border:0; margin-top:14px }
  select { display:block; margin-top:6px; font:inherit }
  input[type=checkbox] { display:inline; width:auto }
  summary { cursor:pointer }
  details { max-height:20dvh; overflow:auto }
  pre { margin:2px 0; white-space:pre-wrap; border-bottom:1px solid var(--line) }
  .actions { gap:8px }
</style>
