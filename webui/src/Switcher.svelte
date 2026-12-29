<script lang="ts">
  import { tick } from 'svelte'
  import { searchBuffers, type Destination } from './commands'

  let { items, select, current }: {
    items: Destination[]; select: (item: Destination) => void; current:number
  } = $props()
  let modal: HTMLDialogElement, input: HTMLInputElement
  let filter = $state(''), cursor = $state(0)
  let results = $derived(searchBuffers(items,filter))
  let active = $derived(Math.min(cursor, results.length - 1))

  export async function open() {
    filter = ''
    cursor = Math.max(0, items.findIndex(x => x.buffer === current))
    modal.showModal()
    await tick()
    input.focus()
    reveal()
  }
  function reveal() {
    modal.querySelector('[aria-selected=true]')?.scrollIntoView({block:'nearest'})
  }
  function pick(item?: Destination) {
    if (!item) return
    modal.close()
    select(item)
  }
  async function keydown(event: KeyboardEvent) {
    if (event.isComposing) return
    if (event.key === 'Enter') {
      event.preventDefault()
      pick(results[active])
    } else if (results.length && ['ArrowDown','ArrowUp'].includes(event.key)) {
      event.preventDefault()
      cursor = (active + (event.key === 'ArrowDown' ? 1 : -1) + results.length) % results.length
      await tick()
      reveal()
    }
  }
</script>

<dialog bind:this={modal} aria-label="Switch buffer" class="switcher">
  <header>Switch buffer<button class="push" aria-label="Close switcher" onclick={() => modal.close()}>×</button></header>
  <input bind:this={input} role="combobox" aria-label="Find buffer" placeholder="Channel, nickname or network"
    aria-expanded="true" aria-controls="destinations" aria-activedescendant={active >= 0 ? 'dest-' + active : undefined}
    autocomplete="off" bind:value={filter} oninput={async () => { cursor = 0; await tick(); reveal() }} onkeydown={keydown}>
  <div id="destinations" role="listbox" aria-label="Buffers">
    {#each results as item,i (item.buffer)}
      <button role="option" id={'dest-' + i} aria-selected={i === active} tabindex="-1" onclick={() => pick(item)}>
        <span>{item.label}</span>
        {#if item.unread}<b>{item.unread}{item.highlights ? '!' : ''}</b>{/if}
        <small class="push">{item.server}</small>
      </button>
    {:else}
      <p>No matching buffers</p>
    {/each}
  </div>
</dialog>
