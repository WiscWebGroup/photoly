import { isAxiosError, type AxiosRequestConfig } from 'axios'
import { http, type Envelope } from './http'
import type { Photo } from '@/composables/usePhotos'

export interface Coverage {
  eligible: number
  supported: number
  ready: number
  pending: number
  failed: number
  unsupported: number
  ratio: number
}
/** Where a model runs. `user` is only an admin setting; capabilities carry the effective value. */
export type Placement = 'server' | 'browser'
export type PlacementSetting = Placement | 'user'
export type AiModelKind = 'image' | 'text'
export type ServerModelKind = AiModelKind | 'people'
export type BrowserTextModel = 'small' | 'full'
/** Effective placement per model for this user. */
export interface PlacementInfo {
  image: Placement
  text: Placement
  /** True where the admin let users choose (the admin value is `user`). */
  choosable?: { image: boolean; text: boolean }
  /** This user's saved choice, where choosable. */
  preference?: Partial<Record<AiModelKind, Placement>>
}
/** What the browser needs to run SigLIP2 and to tag its vectors. */
export interface BrowserModelInfo {
  fingerprint: string
  /** Model folder under `modelBaseUrl` (transformers.js model id). */
  modelName: string
  /** Weights for the image tower and the full text tower, e.g. `fp32`, `fp16`. */
  dtype: string
  /** Admin default for the text tower; users can override on this device. */
  textModel?: BrowserTextModel
  /** SHA-256 per model file, used as the cache revision. */
  files?: Record<string, string>
  /** Download sizes in MB, for the settings text. */
  sizesMB?: Partial<Record<'image' | 'textSmall' | 'textFull', number>>
}
export interface AiCapabilities {
  placement?: PlacementInfo
  /** Absolute or root-relative URL the model files are served from, e.g. `/models/<rev>/`. */
  modelBaseUrl?: string
  browser?: BrowserModelInfo
  similarityThreshold: number | null
  enabled: boolean
  /** An admin can deny search while other AI features keep the library indexed. */
  searchAllowed?: boolean
  /** The user's own AI search switch. */
  searchOn?: boolean
  globalEnabled: boolean
  ready: boolean
  reason: string | null
  profileId: number | null
  profile: { provider: string; modelId: string; dimension: number } | null
  coverage: Coverage
  modalities: string[]
  formats: string[]
  videoFormats?: string[]
  videoSamplingVersion?: number
  limits: {
    textCharacters: number
    imageBytes: number
    imagePixels: number
    topK: number
    videoBytes?: number
    videoFrames?: number
    videoExtractionSeconds?: number
  }
}
export interface AiHit {
  photo: Photo
  score: number
  matchedTimestampMs?: number
}
export interface AiSearchResponse {
  similarityThreshold: number | null
  items: AiHit[]
  profileId: number
  coverage: Coverage
  requestId: string
}
export interface AiFilters {
  topK: number
  namespaceId?: number
  galleryId?: number
}
export interface AiSettings {
  similarity_threshold: number | null
  generation: number
  enabled: boolean
  ai_initialized: boolean
  managed_lifecycle: boolean
  lifecycle_id: number
  ram_policy: 'percent' | 'free'
  ram_max_percent: number
  placement_people?: PlacementSetting
  maintenance: boolean
  search_profile_id: number | null
  building_profile_id: number | null
  loaded_profile_id: number | null
  quota_bytes: number
  scheduler: string
  runtime: string
  device: string
  precision: string
  cpu_threads: number
  background_interval_seconds: number
  background_max_per_minute: number
  cpu_pause_percent: number
  cpu_resume_percent: number
  gpu_pause_percent: number
  gpu_resume_percent: number
  memory_pause_free_mib: number
  memory_resume_free_mib: number
  vram_pause_free_mib: number
  vram_resume_free_mib: number
  disk_pause_free_mib: number
  disk_resume_free_mib: number
  /** Admin placement per model; absent on servers without browser inference. */
  placement_image?: PlacementSetting
  placement_text?: PlacementSetting
  browser_text_model?: BrowserTextModel
}
export type AiChanges = Partial<
  Omit<
    AiSettings,
    | 'generation'
    | 'ai_initialized'
    | 'managed_lifecycle'
    | 'lifecycle_id'
    | 'ram_policy'
    | 'maintenance'
    | 'scheduler'
    | 'runtime'
    | 'loaded_profile_id'
    | 'search_profile_id'
    | 'building_profile_id'
  >
>
export interface FieldRule {
  default: number | null
  minimum: number
  maximum: number
  unit: string
  apply: string
  pairedWith: string | null
  relation: 'less' | 'greater' | null
}
export interface Device {
  device: string
  precision: string
  available: boolean | null
  reason: string | null
}
export interface AdminCapabilities {
  fields: Record<string, FieldRule>
  devices: Device[]
  verified: { fingerprint: string; device: string; precision: string; cpu_threads: number }[]
  maxConcurrency: number
  batchSize: number
}
export interface ProfileSpec {
  provider: string
  model_id: string
  revision: string
  dimension: number
  fingerprint: string
  query_instruction: string
  document_instruction: string
}
export interface AiProfile {
  profileId: number
  provider: string
  dimension: number
  fingerprint: string
  spec: ProfileSpec
  indexStatus: string
  createdAt: string
  coverage: Coverage
  activationBlockers: string[]
  purgeBlockers: string[]
}
export interface ProfileList {
  registry: ProfileSpec[]
  profiles: AiProfile[]
}
export interface AiJob {
  operationId: number
  command: string | null
  generation: number | null
  stage: string
  kind: string
  photoId: number | null
  profileId: number | null
  status: string
  attempts: number
  result: { reason?: string; step?: string }
  createdAt: string
  finishedAt: string | null
}
export interface JobList {
  items: AiJob[]
  nextAfter: number | null
  nextBefore: number | null
}
export interface Resources {
  sampled_at: string
  cpu_percent: number | null
  host_cpu_percent?: number | null
  container_cpu_percent?: number | null
  memory_available: number
  memory_total: number
  disk_free: number
  gpu_percent: number | null
  vram_available: number | null
  vram_total: number | null
  missing: string[]
  free_score: number
}
export interface AiService {
  online: boolean
  heartbeatAt: string | null
  observed: {
    state: string
    reason?: string | string[] | null
    config?: { device: string; precision: string; cpu_threads: number }
    fingerprint?: string | null
    resources?: Resources
    queued?: number
  }
}
export interface StartupProgress {
  stage: string
  lifecycleId: number
  completed: number | null
  total: number | null
  unit: string | null
  updatedAt: string | null
  reason: string | null
  online: boolean
}
/** Server-side model state from the AI worker (Unload / low-memory flows). */
export interface WorkerModel {
  loaded: boolean
  variant?: string
  loadedAt?: string | null
  /** Memory the model needs on the server; the card falls back to its defaults. */
  needMB?: number
}
export interface AiWorker {
  running: boolean
  memoryMB?: number
  restartedAt?: string | null
  restartReason?: string | null
  models?: Partial<Record<ServerModelKind, WorkerModel>>
  /** Memory the Photoly process itself holds. */
  appMemoryMB?: number
}
export interface IndexSources {
  server: number
  browser: number
  waiting: number
  spotCheck?: { checked: number; matched: number; at?: string | null } | null
}
export interface AiStatus {
  worker?: AiWorker
  indexSources?: IndexSources
  startup?: StartupProgress
  smartTag?: import('./smartOrganization').SmartStatus
  settings: AiSettings
  services: Record<string, AiService>
  quota: { estimated_bytes: number; reserved_bytes: number; physical_bytes: number }
  jobs: Record<string, number>
  coverage: Coverage
  buildingCoverage: Coverage | null
  backgroundLimits: {
    lastStartedAt: string | null
    startsLastMinute: number
    nextAllowedAt: string | null
    reason: string | null
    maxConcurrency: number
    batchSize: number
  }
}

export class AiError extends Error {
  constructor(
    public code: string,
    public status = 0,
    /** The response body, for errors that carry data (low-memory needMB / availableMB). */
    public body?: Record<string, unknown>,
  ) {
    super(code)
  }
}
export async function aiCall<T>(config: AxiosRequestConfig): Promise<T> {
  try {
    const { data } = await http.request<Envelope<T> & { error?: string }>({
      timeout: 65000,
      ...config,
    })
    if (![200, 202].includes(data.msgCode))
      throw new AiError(data.error ?? 'request_failed', data.msgCode)
    return data.t
  } catch (e) {
    if (isAxiosError(e) && e.code !== 'ERR_CANCELED')
      throw new AiError(
        e.response?.data?.code ??
          e.response?.data?.error ??
          (e.code === 'ECONNABORTED' ? 'query_timeout' : 'network_error'),
        e.response?.status ?? 0,
        e.response?.data,
      )
    throw e
  }
}
const messages: Record<string, string> = {
  invalid_similarity_threshold: 'Enter a similarity threshold between -1 and 1, or leave it blank.',
  search_settings_changed: 'The similarity threshold changed. Reload recommendations.',
  cursor_expired: 'These recommendations expired. Reload to continue.',
  invalid_cursor: 'These recommendations are no longer available. Reload to continue.',
  disabled: 'AI search is disabled by the administrator.',
  not_enabled_for_user: 'AI search is not enabled for your account.',
  search_off: 'AI search is turned off. You can turn it on in your account settings.',
  ai_not_enabled: 'AI search is not enabled for this account.',
  maintenance: 'AI search is temporarily unavailable during model maintenance.',
  no_active_profile: 'No search index has been activated yet.',
  profile_not_ready: 'The search index is not ready.',
  model_not_ready: 'The model is not ready yet.',
  model_load_failed:
    'The model could not be loaded. Check the selected device and available memory, then Enable AI to retry.',
  model_download_failed:
    'Model download failed. Check the runtime network connection, then Enable AI to retry.',
  model_load_timeout: 'Model startup timed out. Cached files are preserved; Enable AI to retry.',
  index_maintenance_failed:
    'Search index preparation failed. Check the maintenance service, then Enable AI to retry.',
  quota_exceeded:
    'The index storage budget is exhausted. Increase the budget in Advanced settings.',
  runtime_offline: 'The AI runtime is offline.',
  runtime_unconfigured: 'The AI runtime is not configured.',
  model_restarting: 'The model is restarting.',
  user_query_busy: 'Your previous query is still running. Please wait before trying again.',
  runtime_busy: 'The AI service is busy. Please try again shortly.',
  query_timeout: 'The query timed out. Please try again.',
  inference_timeout: 'Inference timed out. Please try again.',
  device_unavailable: 'The selected inference device is unavailable.',
  unsupported_operator: 'This model uses an operation unsupported by the selected device.',
  out_of_memory: 'The model has insufficient memory. Contact an administrator.',
  invalid_image: 'This image cannot be decoded.',
  unsupported_image: 'This image format is not supported.',
  empty_image: 'The image is empty.',
  image_too_large: 'The image exceeds the file size limit.',
  image_too_many_pixels: 'The image exceeds the pixel limit.',
  text_token_limit: 'The text is too long for this model. Please shorten it.',
  generation_conflict:
    'Settings changed in another session. Review the latest values before saving again.',
  unload_before_thread_change: 'Unload the model before changing CPU threads.',
  unload_before_device_change: 'Unload the model before changing device or precision.',
  profile_changed: 'The active model changed. Please search again.',
  stale_content: 'The source image changed. Please search again.',
  photo_not_found: 'The source photo is no longer available.',
  filter_not_found: 'The selected folder or album is no longer available.',
  admin_required: 'Administrator access is required.',
  unauthenticated: 'Please sign in again.',
  invalid_video: 'This video is damaged or cannot be decoded.',
  video_stream_missing: 'This file has no video stream.',
  video_frame_missing: 'No usable video frames could be decoded.',
  video_decode_timeout: 'Video decoding timed out. Please retry.',
  video_decoder_unavailable: 'Video decoding is unavailable on the server.',
  video_too_large: 'This video exceeds the upload size limit.',
  video_frame_too_large: 'This video exceeds the supported frame dimensions.',
  network_error: 'The service could not be reached. Please retry.',
  activation_not_ready: 'The model, index or coverage is not ready for activation.',
  maintenance_required: 'Enter maintenance before switching or rebuilding profiles.',
  profile_in_use: 'This profile is still in use.',
  'low-memory': 'The server may not have enough memory to load this model.',
  'worker-died':
    'The AI worker stopped, most likely out of memory. Photoly keeps running; try again.',
  browser_search_failed:
    'The search model could not run in this browser. Try searching on the server, or check AI settings.',
  browser_index_failed: 'This browser could not index the photo. The server will.',
  placement_not_allowed: 'Your admin does not let you choose where AI runs.',
  fingerprint_mismatch: 'The search model changed. Reload the page to get the current one.',
}
export function aiMessage(error: unknown): string {
  const code =
    error instanceof AiError ? error.code : typeof error === 'string' ? error : 'network_error'
  return messages[code] ?? code.replaceAll('_', ' ')
}
export const activeJob = (job: AiJob) => ['queued', 'running'].includes(job.status)
export const bytesLabel = (bytes: number | null | undefined) =>
  bytes == null ? 'Unknown' : `${(bytes / 1024 ** 3).toFixed(2)} GiB`
