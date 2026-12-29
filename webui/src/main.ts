import { mount } from 'svelte'
import Chat from './Chat.svelte'
import './chat.css'

const target = document.getElementById('chat')!
target.replaceChildren()
mount(Chat, { target, props: { session: target.dataset.session! } })
