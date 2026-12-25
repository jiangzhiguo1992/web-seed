import { createApp } from 'vue'
import App from './App.vue'
import { installAdminRouter } from './router'
import { bootstrapAdminApp } from './providers/bootstrap'
import './styles/global.css'

installAdminRouter()
bootstrapAdminApp()
createApp(App).mount('#app')
