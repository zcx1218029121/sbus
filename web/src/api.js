// 后端统一返回 { code, data, msg }：code=200 成功，其余为失败。
// 校验失败时 data 是 configcheck.Report（含 issues 明细），原样抛给调用方展示。

const BASE = '/api/v1'

async function request(path, options = {}) {
  let res
  try {
    res = await fetch(BASE + path, {
      headers: { 'Content-Type': 'application/json' },
      ...options,
    })
  } catch (e) {
    throw new Error('无法连接服务')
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
  liveSnapshot: () => request('/live'),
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
