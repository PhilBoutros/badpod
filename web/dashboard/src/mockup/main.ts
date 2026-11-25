import { mount } from 'svelte'
import './mockup.css'
import Mockup from './Mockup.svelte'

const app = mount(Mockup, { target: document.getElementById('app')! })

export default app
