import { defineStore } from 'pinia'
import { apiErrorMessage } from '@/services/http'
import { conversationService, type ConversationListParams } from '@/services/conversation.service'
import type { Conversation } from '@/types/canonical'

export const useConversationStore = defineStore('conversations', {
  state: () => ({
    items: [] as Conversation[],
    total: 0,
    loading: false,
    error: '',
    currentId: '' as string,
  }),
  actions: {
    async fetch(params: ConversationListParams = {}) {
      this.loading = true
      this.error = ''
      try {
        const res = await conversationService.list(params)
        this.items = res.items
        this.total = res.total ?? res.items.length
      } catch (err) {
        this.error = apiErrorMessage(err)
      } finally {
        this.loading = false
      }
    },
  },
})
