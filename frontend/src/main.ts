import { createApp } from 'vue'
import App from './App.vue'
import router from './router'
import '@fontsource-variable/newsreader/opsz.css'
import '@fontsource-variable/newsreader/opsz-italic.css'
import './tokens.css'

createApp(App).use(router).mount('#app')
