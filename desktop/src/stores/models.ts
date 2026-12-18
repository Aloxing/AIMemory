import { defineStore } from 'pinia'
import { apiErrorMessage } from '@/services/http'
import { modelService } from '@/services/model.service'
import type { Model, ModelProfile, Provider } from '@/types/model'

export const useModelStore = defineStore('models', {
  state: () => ({
    providers: [] as Provider[],
    models: [] as Model[],
    profiles: [] as ModelProfile[],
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
        const [providers, models, profiles] = await Promise.all([
          modelService.providers(),
          modelService.models(),
          modelService.profiles(),
        ])
        this.providers = providers
        this.models = models
        this.profiles = profiles
        this.loaded = true
      } catch (err) {
        this.error = apiErrorMessage(err)
      } finally {
        this.loading = false
      }
    },
  },
})
