// 后端统一返回 { code, data, msg }：code=200 成功，其余为失败。
// 校验失败时 data 是 configcheck.Report（含 issues 明细），原样抛给调用方展示。

const BASE = '/api/v1'

// v1 之外还有 /api/sys/*，传入以 /api/ 开头的路径时按绝对路径处理
function resolveUrl(path) {
  return path.startsWith('/api/') ? path : BASE + path
}

async function request(path, options = {}) {
  let res
  try {
    res = await fetch(resolveUrl(path), {
      headers: { 'Content-Type': 'application/json' },
      ...options,
    })
  } catch (e) {
    throw new Error('无法连接服务')
  }

  if (res.status === 401) {
    // 会话失效：回登录页，并记住原来要去哪
    if (window.location.pathname !== '/login') {
      const here = window.location.pathname + window.location.search
      window.location.href = `/login?redirect=${encodeURIComponent(here)}`
    }
    const err = new Error('未登录或登录已过期')
    err.status = 401
    throw err
  }

  if (!res.ok && res.status !== 200) {
    throw new Error(`HTTP ${res.status}`)
  }

  let body
  try {
    body = await res.json()
  } catch (e) {
    throw new Error('服务返回异常（连接可能已断开）')
  }

  if (body.code !== 200) {
    const err = new Error(body.msg || '请求失败')
    err.code = body.code
    err.report = body.data // 校验失败时这里是 Report
    throw err
  }
  return body.data
}

// 会话状态缓存：避免每次路由跳转都打一次 /me
let sessionCache = null
let sessionAt = 0
const SESSION_TTL = 30 * 1000

// checkSession 返回 {authEnabled, authed, user}
export async function checkSession(force = false) {
  const now = Date.now()
  if (!force && sessionCache && now - sessionAt < SESSION_TTL) {
    return sessionCache
  }
  try {
    sessionCache = await request('/me')
  } catch {
    sessionCache = { authEnabled: true, authed: false }
  }
  sessionAt = now
  return sessionCache
}

export function resetSessionCache() {
  sessionCache = null
  sessionAt = 0
}

export const api = {
  listModels: () => request('/models'),
  getModel: (id) => request(`/models/${encodeURIComponent(id)}`),
  putModel: (id, model) =>
    request(`/models/${encodeURIComponent(id)}`, {
      method: 'PUT',
      body: JSON.stringify(model),
    }),
  deleteModel: (id) =>
    request(`/models/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  validateModel: (model) =>
    request('/models/validate', {
      method: 'POST',
      body: JSON.stringify(model),
    }),
  listChannels: () => request('/channels'),
  putChannel: (id, payload) =>
    request(`/channels/${encodeURIComponent(id)}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  deleteChannel: (id) =>
    request(`/channels/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  listProtocols: () => request('/api/sys/protocols'),
  listProtocolMetas: () => request('/protocols'),
  liveSnapshot: () => request('/live'),

  // 登录
  me: () => request('/me'),
  login: (username, password) =>
    request('/login', { method: 'POST', body: JSON.stringify({ username, password }) }),
  logout: () => request('/logout', { method: 'POST' }),

  // 任务定义（编排与下发解耦）
  listJobs: () => request('/jobs'),
  listStepTemplates: () => request('/step-templates'),
  getJob: (id) => request(`/jobs/${id}`),
  createJob: (payload) =>
    request('/jobs', { method: 'POST', body: JSON.stringify(payload) }),
  updateJob: (id, payload) =>
    request(`/jobs/${id}`, { method: 'PUT', body: JSON.stringify(payload) }),
  deleteJob: (id) => request(`/jobs/${id}`, { method: 'DELETE' }),
  runJob: (id) => request(`/jobs/${id}/run`, { method: 'POST' }),

  // 局域协同
  getNorthConfig: () => request('/north/config'),
  saveNorthConfig: (cfg) =>
    request('/north/config', { method: 'PUT', body: JSON.stringify(cfg) }),
  testReportScript: (script, sample = '') =>
    request('/report/script/test', { method: 'POST', body: JSON.stringify({ script, sample }) }),
  getReportConfig: () => request('/report/config'),
  saveReportConfig: (c) =>
    request('/report/config', { method: 'PUT', body: JSON.stringify(c) }),
  pointOptions: () => request('/point-options'),
  northCodecs: () => request('/north/codecs'),
  listNorthChannels: () => request('/north/channels'),
  saveNorthChannel: (c) =>
    request('/north/channels', { method: 'POST', body: JSON.stringify(c) }),
  deleteNorthChannel: (id) => request(`/north/channels/${id}`, { method: 'DELETE' }),
  listNorthTopics: () => request('/north/topics'),
  createNorthTopic: (t) =>
    request('/north/topics', { method: 'POST', body: JSON.stringify(t) }),
  updateNorthTopic: (id, t) =>
    request(`/north/topics/${id}`, { method: 'PUT', body: JSON.stringify(t) }),
  deleteNorthTopic: (id) => request(`/north/topics/${id}`, { method: 'DELETE' }),
  testNorthTopic: (t) =>
    request('/north/topics/test', { method: 'POST', body: JSON.stringify(t) }),
  getBusConfig: () => request('/bus/config'),
  saveBusConfig: (cfg) =>
    request('/bus/config', { method: 'PUT', body: JSON.stringify(cfg) }),
  busPeers: () => request('/bus/peers'),
  listBranches: (limit = 50, job = '') =>
    request(`/branch?limit=${limit}${job ? `&job=${encodeURIComponent(job)}` : ''}`),
  getBranch: (seq) => request(`/branch/${encodeURIComponent(seq)}`),
  createBranch: (payload) =>
    request('/branch', { method: 'POST', body: JSON.stringify(payload) }),
}

// 后端 conf.Device 没有 json tag，序列化出来是首字母大写的键（Address / Rtu / P ...）。
// 这里统一归一化成前端内部结构，兼容大写与小写两种形式。
export function normalizeChannel(id, raw) {
  const r = raw || {}
  const rtu = r.Rtu || r.rtu || {}
  return {
    id,
    p: r.P || r.p || '',
    address: r.Address || r.address || '',
    delay: r.Delay ?? r.delay ?? 0,
    timeOut: r.TimeOut ?? r.timeOut ?? 0,
    rtuName: rtu.Name || rtu.name || '',
    baud: rtu.Baud ?? rtu.baud ?? 9600,
    parity: rtu.Parity || rtu.parity || 'N',
    size: rtu.Size ?? rtu.size ?? 8,
    stopBits: rtu.StopBits ?? rtu.stopBits ?? 1,
  }
}

// 通道写入体。后端 json.Unmarshal 对字段名大小写不敏感，统一用小写。
export function channelPayload(c) {
  return {
    p: c.p,
    address: c.address || '',
    delay: Number(c.delay) || 0,
    timeOut: Number(c.timeOut) || 0,
    rtu: {
      name: c.rtuName || '',
      baud: Number(c.baud) || 0,
      parity: c.parity || 'N',
      size: Number(c.size) || 8,
      stopBits: Number(c.stopBits) || 1,
    },
  }
}

// 点位类型，与 trcb.Type 一一对应
export const POINT_TYPES = [
  { value: 0, label: 'Uint16' },
  { value: 1, label: 'Int16' },
  { value: 2, label: 'Int32' },
  { value: 3, label: 'Uint32' },
  { value: 4, label: 'Float32' },
  { value: 5, label: 'Float64' },
  { value: 6, label: 'Int64' },
  { value: 7, label: 'Uint64' },
  { value: 8, label: 'Uint8' },
  { value: 9, label: 'Int8' },
  { value: 10, label: 'Hex' },
  { value: 11, label: 'Str' },
  { value: 12, label: 'Arry' },
  { value: 13, label: 'JsonArry' },
]

// 读写权限，与 trcb.Act 一一对应
export const POINT_ACTS = [
  { value: 0, label: '只读' },
  { value: 1, label: '只写' },
  { value: 2, label: '读写' },
]

// 新建点位时的默认值。保留后端所有字段，避免保存时丢字段。
export function emptyPoint() {
  return {
    id: '',
    name: '',
    des: '',
    symbol: '',
    address: '',
    type: 0,
    rate: 1,
    act: 0,
    max: 0,
    min: 0,
    step: 0,
    default: 0,
    interval: 0,
    er: false,
    ms: false,
    ca: '',
    per: '',
    meta: {},
  }
}

export function emptyModel() {
  return {
    id: '',
    name: '',
    device: '',
    interval: 1000,
    EnableReport: false,
    meta: {},
    points: [],
  }
}
