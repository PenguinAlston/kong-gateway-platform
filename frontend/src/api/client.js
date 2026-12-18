import axios from 'axios'

const client = axios.create({ baseURL: '/api/v1' })

client.interceptors.request.use((config) => {
  const token = localStorage.getItem('token')
  if (token) config.headers.Authorization = `Bearer ${token}`
  return config
})

client.interceptors.response.use(
  (res) => res,
  (err) => {
    if (err.response?.status === 401) {
      localStorage.removeItem('token')
      window.location.href = '/login'
    }
    return Promise.reject(err)
  }
)

export const isAuthenticated = () => !!localStorage.getItem('token')

export const auth = {
  login: (data) => client.post('/auth/login', data).then((r) => r.data),
}

export const dashboard = {
  get: () => client.get('/dashboard').then((r) => r.data),
}

export const tenants = {
  list: () => client.get('/tenants').then((r) => r.data),
  create: (data) => client.post('/tenants', data).then((r) => r.data),
  get: (id) => client.get(`/tenants/${id}`).then((r) => r.data),
}

export const services = {
  list: () => client.get('/services').then((r) => r.data),
  create: (data) => client.post('/services', data).then((r) => r.data),
  update: (id, data) => client.put(`/services/${id}`, data).then((r) => r.data),
  remove: (id) => client.delete(`/services/${id}`).then((r) => r.data),
}

export const routes = {
  list: () => client.get('/routes').then((r) => r.data),
  create: (data) => client.post('/routes', data).then((r) => r.data),
  update: (id, data) => client.put(`/routes/${id}`, data).then((r) => r.data),
  remove: (id) => client.delete(`/routes/${id}`).then((r) => r.data),
}

export const credentials = {
  list: () => client.get('/credentials').then((r) => r.data),
  create: (data) => client.post('/credentials', data).then((r) => r.data),
  revoke: (id) => client.post(`/credentials/${id}/revoke`).then((r) => r.data),
}

export default client
