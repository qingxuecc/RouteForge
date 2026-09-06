import type { Pinia } from 'pinia'
import { createRouter, createWebHistory } from 'vue-router'

import { useAuthStore } from './stores/auth'

export function createAppRouter(pinia: Pinia) {
  const router = createRouter({
    history: createWebHistory(),
    routes: [
      { path: '/setup', component: () => import('./pages/SetupPage.vue') },
      { path: '/login', component: () => import('./pages/LoginPage.vue') },
      {
        path: '/', component: () => import('./layouts/AppShell.vue'), meta: { requiresAuth: true },
        children: [
          { path: '', redirect: '/dashboard' },
          { path: 'dashboard', component: () => import('./pages/DashboardPage.vue'), meta: { title: '运行概览' } },
          { path: 'performance', component: () => import('./pages/PerformancePage.vue'), meta: { title: '性能监控' } },
          { path: 'interfaces', component: () => import('./pages/InterfacesPage.vue'), meta: { title: '接口管理' } },
          { path: 'network/lan', component: () => import('./pages/LanPage.vue'), meta: { title: 'LAN、VLAN 与 Guest' } },
          { path: 'network/ipv6', component: () => import('./pages/IPv6Page.vue'), meta: { title: 'IPv6 PD / RA' } },
          { path: 'network/wan', component: () => import('./pages/WANPage.vue'), meta: { title: 'WAN 与 PPPoE' } },
          { path: 'network/multi-wan', component: () => import('./pages/MultiWANPage.vue'), meta: { title: 'Multi-WAN 与策略路由' } },
          { path: 'network/qos', component: () => import('./pages/QoSPage.vue'), meta: { title: 'QoS / CAKE' } },
          { path: 'firewall', component: () => import('./pages/FirewallPage.vue'), meta: { title: '防火墙与端口转发' } },
          { path: 'wireguard', component: () => import('./pages/WireGuardPage.vue'), meta: { title: 'WireGuard' } },
          { path: 'services/dhcp-dns', component: () => import('./pages/LanPage.vue'), meta: { title: 'DHCP / DNS' } },
          { path: 'services/docker', component: () => import('./pages/DockerPage.vue'), meta: { title: 'Docker 发现' } },
          { path: 'system/changesets', component: () => import('./pages/ChangeSetsPage.vue'), meta: { title: 'ChangeSet' } },
          { path: 'system/audit', component: () => import('./pages/AuditPage.vue'), meta: { title: '审计日志' } },
          { path: 'system/account', component: () => import('./pages/AccountPage.vue'), meta: { title: '管理员设置' } },
        ],
      },
      { path: '/:pathMatch(.*)*', redirect: '/dashboard' },
    ],
  })

  router.beforeEach(async (to) => {
    const auth = useAuthStore(pinia)
    if (auth.phase === 'loading') {
      try { await auth.initialize() } catch { return '/login' }
    }
    if (auth.phase === 'setup' && to.path !== '/setup') return '/setup'
    if (auth.phase !== 'setup' && to.path === '/setup') return auth.phase === 'authenticated' ? '/dashboard' : '/login'
    if (to.meta.requiresAuth && auth.phase !== 'authenticated') return '/login'
    if (to.path === '/login' && auth.phase === 'authenticated') return '/dashboard'
    return true
  })
  return router
}
