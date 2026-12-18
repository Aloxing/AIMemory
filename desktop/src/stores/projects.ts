import { defineStore } from 'pinia'
import { apiErrorMessage } from '@/services/http'
import { projectService } from '@/services/project.service'
import type { Project } from '@/types/project'

export const useProjectStore = defineStore('projects', {
  state: () => ({
    items: [] as Project[],
    loading: false,
    error: '',
    loaded: false,
  }),
  actions: {
    async fetch(force = false) {
      if (this.loading) return
      if (this.loaded && !force) return
      this.loading = true
      this.error = ''
      try {
        const res = await projectService.list()
        this.items = res.items
        this.loaded = true
      } catch (err) {
        this.error = apiErrorMessage(err)
      } finally {
        this.loading = false
      }
    },
    async reload() {
      this.loaded = false
      await this.fetch(true)
    },
    upsert(project: Project) {
      const idx = this.items.findIndex((p) => p.id === project.id)
      if (idx >= 0) this.items[idx] = project
      else this.items.unshift(project)
    },
  },
})
