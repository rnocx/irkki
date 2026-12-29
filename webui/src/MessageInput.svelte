<script lang="ts">
  import { tick } from 'svelte'
  import { complete, recall, suggestions, type Completion, type Entry, type History } from './composer'

  let { draft = $bindable(), members, sending, nick, name, transfer }: {
    draft: Entry & { history: History; uncertain: boolean; confirm: number; error: string }
    members: { Nick: string }[]
    sending: boolean
    nick: string
    name: string
    transfer:(data:DataTransfer, input:HTMLInputElement, drop:boolean)=>boolean
  } = $props()

  let input: HTMLInputElement
  let match = $state.raw<Completion>()
  let index = $state(-1)
  let offset = $derived(Math.max(0, index - 2))
  let dismissed = false

  function clear() {
    match = undefined
    index = -1
  }

  function edited() {
    draft.error = ''
    draft.confirm = 0
    draft.uncertain = false
  }

  function changed(event: Event) {
    edited()
    dismissed = false
    draft.text = input.value
    clear()
    if (!(event as InputEvent).isComposing) match = suggestions(input.value, input.selectionStart!, members, false)
  }

  async function replace(text: string, caret = text.length) {
    draft.text = text
    await tick()
    if (input?.isConnected && input.value === text) input.setSelectionRange(caret, caret)
  }

  function apply(i: number, picked = false) {
    if (!match || sending) return
    const result = complete(match, i)
    edited()
    index = i
    replace(result.text, result.caret)
    if (picked || match.names.length === 1) clear()
    input.focus()
  }

  function keydown(event: KeyboardEvent) {
    if (sending || event.isComposing || event.ctrlKey || event.metaKey || event.altKey) return
    const key = event.key
    if (key === 'Escape' && match) {
      event.preventDefault()
      event.stopPropagation()
      if (index >= 0) replace(match.text, match.caret)
      clear()
      dismissed = true
      return
    }
    if (key === 'Tab' && !dismissed && input.selectionStart === input.selectionEnd &&
        !draft.uncertain && !draft.confirm) {
      match ??= suggestions(input.value, input.selectionStart!, members, true)
      if (!match) return
      event.preventDefault()
      const count = match.names.length
      apply(event.shiftKey ? (index <= 0 ? count - 1 : index - 1) : (index + 1) % count)
      return
    }
    if (key === 'Shift') return
    clear()
    dismissed = false
    if (event.shiftKey || draft.uncertain || draft.confirm || input.selectionStart !== input.selectionEnd) return
    if (key !== 'ArrowUp' && key !== 'ArrowDown' && key !== 'Escape') return
    if (browse(key === 'Escape' ? 'restore' : key === 'ArrowUp' ? -1 : 1)) {
      event.preventDefault()
      event.stopPropagation()
    }
  }

  function browse(direction: -1 | 1 | 'restore') {
    if (sending || draft.uncertain || draft.confirm) return false
    const entry = recall(draft.history, draft, direction)
    if (!entry) return false
    clear()
    draft.error = ''
    replace(entry.text)
    input.focus()
    return true
  }
</script>

<label class="prompt" for="message" title={nick}><bdi>{nick}</bdi> &gt;</label>
<input id="message" bind:this={input} aria-label="Message" value={draft.text} readonly={sending} autocomplete="off" maxlength="4096"
  placeholder={'Message ' + name}
  title="Tab completes a nickname. Up and Down browse sent messages. Escape restores your draft."
  onkeydown={keydown} oninput={changed} onclick={clear} onblur={clear}
  onpaste={e => {
    if (!e.clipboardData || transfer(e.clipboardData,input,false)) e.preventDefault()
  }}
  ondragover={e => e.preventDefault()}
  ondrop={e => {
    e.preventDefault()
    if (e.dataTransfer) transfer(e.dataTransfer,input,true)
  }}>
{#if match && !sending}
  <div class="suggestions" role="group" aria-label="Nickname suggestions">
    {#each match.names.slice(offset,offset+6) as nick, i}
      <button type="button" tabindex="-1" aria-pressed={index === i + offset}
        onpointerdown={e => e.preventDefault()} onclick={() => apply(i + offset, true)}>{nick}</button>
    {/each}
  </div>
{:else if draft.history.sent.length && !draft.uncertain && !draft.confirm}
  {#if draft.history.pending}
    <div class="suggestions history" role="group" aria-label="Sent messages">
      <button type="button" disabled={sending || !draft.history.index} aria-label="Older sent message"
        onclick={() => browse(-1)}>↑</button>
      <small>{draft.history.index + 1} / {draft.history.sent.length}</small>
      <button type="button" disabled={sending} aria-label="Newer sent message"
        onclick={() => browse(1)}>↓</button>
      <button type="button" class="push" disabled={sending} onclick={() => browse('restore')}>Restore draft</button>
    </div>
  {:else}
    <button type="button" aria-label="Sent messages" title="Recall sent messages" disabled={sending} onclick={() => browse(-1)}>
      <svg viewBox="0 0 24 24"><path d="M3 4v6h6M3 10a9 9 0 1 1 2 8M12 7v5l3 2"/></svg>
    </button>
  {/if}
{/if}
