<script lang="ts">
  import { clamp } from './preferences'
  let { width = $bindable(), left=false }: {width:number; left?:boolean} = $props()
  let start = 0, original = 0
  function resize(value:number) {
    width = left ? clamp(value,156,360) : clamp(value,106,310)
  }
</script>

<button class={{divider:true,left}} title="Drag to resize. Double-click to reset."
  aria-label={left ? 'Resize buffer list' : 'Resize member list'}
  onpointerdown={e => {
    if (e.button !== 0) return
    e.currentTarget.setPointerCapture(e.pointerId)
    start = e.clientX
    original = width
  }}
  onpointermove={e => {
    if (e.currentTarget.hasPointerCapture(e.pointerId) && e.buttons)
      resize(original + (left ? 1 : -1)*(e.clientX-start))
  }}
  onkeydown={e => {
    if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') {
      e.preventDefault()
      resize(width + ((e.key === 'ArrowRight') === left ? 8 : -8))
    }
  }}
  ondblclick={() => resize(left ? 184 : 150)}
></button>
