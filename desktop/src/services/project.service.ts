import { http, downloadApiFile } from './http'
import type { Conversation } from '@/types/canonical'
import type { Project, ProjectDecision, ProjectDocument, ProjectInput, ProjectTask } from '@/types/project'

export const projectService = {
  async list() {
    const { data } = await http.get<{ items: Project[]; total: number }>('/projects')
    return data
  },
  async get(id: string) {
    return (await http.get<Project>(`/projects/${id}`)).data
  },
  async create(input: ProjectInput) {
    return (await http.post<Project>('/projects', input)).data
  },
  async update(id: string, input: Partial<ProjectInput>) {
    return (await http.patch<Project>(`/projects/${id}`, input)).data
  },
  async remove(id: string) {
    await http.delete(`/projects/${id}`)
  },
  async documents(projectId: string) {
    return (await http.get<{ items: ProjectDocument[] }>(`/projects/${projectId}/documents`)).data.items
  },
  async createDocument(projectId: string, input: { title: string; content: string; mime_type?: string; source_url?: string }) {
    return (await http.post<ProjectDocument>(`/projects/${projectId}/documents`, input)).data
  },
  async updateDocument(id: string, input: Partial<{ title: string; content: string; mime_type: string; source_url: string }>) {
    return (await http.patch<ProjectDocument>(`/documents/${id}`, input)).data
  },
  async removeDocument(id: string) {
    await http.delete(`/documents/${id}`)
  },
  async decisions(projectId: string, status?: string) {
    return (await http.get<{ items: ProjectDecision[] }>(`/projects/${projectId}/decisions`, { params: status ? { status } : {} })).data.items
  },
  async createDecision(projectId: string, input: { title: string; content: string; status?: string }) {
    return (await http.post<ProjectDecision>(`/projects/${projectId}/decisions`, input)).data
  },
  async updateDecision(id: string, input: Partial<{ title: string; content: string; status: string }>) {
    return (await http.patch<ProjectDecision>(`/decisions/${id}`, input)).data
  },
  async removeDecision(id: string) {
    await http.delete(`/decisions/${id}`)
  },
  async tasks(projectId: string, status?: string) {
    return (await http.get<{ items: ProjectTask[] }>(`/projects/${projectId}/tasks`, { params: status ? { status } : {} })).data.items
  },
  async createTask(projectId: string, input: { title: string; description?: string; status?: string; priority?: string }) {
    return (await http.post<ProjectTask>(`/projects/${projectId}/tasks`, input)).data
  },
  async updateTask(id: string, input: Partial<{ title: string; description: string; status: string; priority: string }>) {
    return (await http.patch<ProjectTask>(`/tasks/${id}`, input)).data
  },
  async removeTask(id: string) {
    await http.delete(`/tasks/${id}`)
  },
  async conversations(projectId: string) {
    return (await http.get<{ items: Conversation[] }>('/conversations', { params: { project_id: projectId } })).data.items
  },
  async exportProject(id: string, includeReasoning: boolean) {
    return downloadApiFile(`/projects/${id}/export`, `aimemory-project-${id}.json`, {
      include_reasoning: includeReasoning ? 'true' : 'false',
    })
  },
}
