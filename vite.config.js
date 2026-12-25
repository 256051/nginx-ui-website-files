import vue from '@vitejs/plugin-vue'
import { defineNginxUiPluginConfig } from '@nginxui/plugin-sdk/vite'
const config = defineNginxUiPluginConfig({ id: 'io.github.256051.website-files', entry: 'src/main.js' })
config.plugins = [vue(), ...(config.plugins || [])]
export default config
