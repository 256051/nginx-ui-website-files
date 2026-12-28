import { defineNginxUIPlugin, registerPlugin } from '@nginxui/plugin-sdk'
import { defineComponent, h } from 'vue'
import Files from './Files.vue'
import { readAdmins } from './users.js'

registerPlugin(
  'io.github.256051.website-files',
  defineNginxUIPlugin({
    setup(registry) {
      registry.registerRoute(
        {
          path: 'website-files',
          name: 'Website Files',
          meta: { name: () => '文件管理', adminOnly: true },
          component: defineComponent({
            name: 'WebsiteFiles',
            setup: () => () =>
              h(Files, { api: registry.http, listAdmins: () => readAdmins(registry.coreHttp) }),
          }),
        },
        { parent: 'Manage Sites', order: 60 },
      )
    },
  }),
)
