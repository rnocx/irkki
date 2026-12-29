<script lang="ts">
  import { defaults, type Preferences } from './preferences'
  let { prefs = $bindable(), notify, toggle, supported }: {
    prefs:Preferences; notify:boolean; toggle:()=>void; supported:boolean
  } = $props()
  let modal:HTMLDialogElement
  export function open() { modal.showModal() }
</script>

<dialog bind:this={modal} class="settings" aria-label="Web settings" closedby="any">
  <header>Web settings<button class="push" aria-label="Close settings" onclick={() => modal.close()}>×</button></header>
  <label>Message density
    <select bind:value={prefs.density}><option>Compact</option><option>Normal</option><option>Relaxed</option></select>
  </label>
  <label>Chat font size
    <select bind:value={prefs.font}>{#each [12,13,14,15,16,17,18,19,20] as size}<option value={size}>{size} px</option>{/each}</select>
  </label>
  <label>Timestamps
    <select bind:value={prefs.timestamps}><option>Minutes</option><option>Seconds</option><option>Off</option></select>
  </label>
  <label>Show joins, parts and quits<input type="checkbox" bind:checked={prefs.events}></label>
  <label>Show typing indicators<input type="checkbox" bind:checked={prefs.typing}></label>
  <label>Restore buffer and position<input type="checkbox" bind:checked={prefs.remember}></label>
  <label>Offer image previews<input type="checkbox" bind:checked={prefs.previews}></label>
  {#if prefs.previews}<small>Opening a preview contacts the image host and reveals your IP address.</small>{/if}
  {#if supported}
    <label>Desktop alerts in this tab<input type="checkbox" checked={notify} onchange={e => { e.currentTarget.checked = notify; toggle() }}></label>
    {#if Notification.permission === 'denied'}<small>Allow notifications in your browser settings first.</small>{/if}
  {/if}
  <p>Alt + ← / → switches buffers. Add Shift to visit unread buffers. Ctrl or ⌘ + K opens search.</p>
  <div class="choices">
    <button onclick={() => prefs = {...defaults}}>Reset display</button>
    <button class="accept" onclick={() => modal.close()}>Done</button>
  </div>
</dialog>
