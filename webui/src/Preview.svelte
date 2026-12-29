<script lang="ts">
  let {href}: {href:string} = $props()
  let open = $state(false), failed = $state(false)
</script>
<button class="preview" aria-expanded={open} onclick={() => { failed=false; open=!open }}>{open ? 'Hide image' : 'Preview'}</button>
{#if open}
  {#if failed}<small>Image unavailable</small>
  {:else}
    <img class="inline-image" src={href} alt="Linked preview" referrerpolicy="no-referrer" decoding="async" onerror={() => failed=true}>
  {/if}
{/if}
