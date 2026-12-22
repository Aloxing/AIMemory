import type { Conversation } from './canonical'
import type { KnowledgeNode } from './knowledge'

export type MemoryKind = 'knowledge' | 'conversation'

/** A knowledge node or conversation shown together in the overview memory list. */
export interface MemoryItem {
  key: string
  kind: MemoryKind
  id: string
  title: string
  projectId: string | null
  projectName: string
  updatedAt: string
  category: string
  status: string
  version: number | null
  sourceConversationId: string | null
  messageCount: number | null
  sourceModel: string | null
  sourceProtocol: string | null
  actor: string | null
  tags: string[]
  content: string
  node?: KnowledgeNode
  conversation?: Conversation
}
