import { expect, test, type Page } from '@playwright/test'

async function mockAPI(page: Page, initialized: boolean): Promise<Map<string, number>> {
  const requests = new Map<string, number>()
  const availableInterfaces = Array.from({ length: 12 }, (_, index) => ({
    observedId: `ifname:enp${index + 1}s0`, ifname: `enp${index + 1}s0`, mac: `02:00:00:00:00:${String(index + 1).padStart(2, '0')}`,
    mtu: 1500, flags: ['up', 'broadcast', 'multicast'], addresses: [], isLoopback: false, bindingState: 'unmanaged', allowedActions: ['manage'],
  }))
  await page.route('**/api/v1/**', async (route) => {
    const path = new URL(route.request().url()).pathname
    requests.set(path, (requests.get(path) ?? 0) + 1)
    let body: unknown = {}
    if (path === '/api/v1/setup/status') body = { initialized, setupAllowed: true }
    else if (path === '/api/v1/session/keepalive') body = { actor: 'admin', expiresAt: new Date(Date.now() + 1_800_000).toISOString() }
    else if (path === '/api/v1/status') body = { status: 'healthy', generation: 3, interfaces: 0, missingBindings: 0 }
    else if (path === '/api/v1/interfaces') body = { generation: 3, items: [{ observedId: 'ifname:lo', ifname: 'lo', mac: '', mtu: 65536, flags: null, addresses: null, isLoopback: true, bindingState: 'unmanaged', allowedActions: null }, ...availableInterfaces] }
    else if (path === '/api/v1/network/settings') body = { generation: 3, lan: { bridgeName: 'br-lan', cidr: '10.10.1.1/24', portInterfaceIds: [] }, dhcp: { enabled: true, rangeStart: '10.10.1.100', rangeEnd: '10.10.1.200', lease: '12h', domain: 'lan', upstreamDns: [] }, forwarding: { enabled: true } }
    else if (path === '/api/v1/network/segments') body = { generation: 3, items: [{ id: 'lan', name: 'LAN', kind: 'lan', bridgeName: 'br-lan', ipv4Cidr: '10.10.1.1/24', dhcp: { enabled: true, rangeStart: '10.10.1.100', rangeEnd: '10.10.1.200', lease: '12h', domain: 'lan', upstreamDns: [] }, attachments: [] }] }
    else if (path === '/api/v1/network/bridges') body = { generation: 3, items: [{
      observed: { ifname: 'br-office', mac: '02:00:00:00:10:01', mtu: 1500, addresses: ['192.168.50.1/24'], ports: [{ ifname: 'enp3s0', mac: '02:00:00:00:00:03', mtu: 1500 }], connections: [{ id: 'Office LAN', uuid: 'office-bridge', type: 'bridge', device: 'br-office' }] },
      ownership: 'external', adoptable: true, suggestedSegment: { id: 'office', name: 'br-office', kind: 'guest', bridgeName: 'br-office', ipv4Cidr: '192.168.50.1/24', dhcp: { enabled: false, rangeStart: '', rangeEnd: '', lease: '12h', domain: 'office', upstreamDns: [] }, attachments: [] },
      takeoverConnectionIds: ['Office LAN'], conflicts: [{ severity: 'warning', code: 'networkmanager_profiles_will_be_replaced', message: '应用 ChangeSet 时将替换关联的 NetworkManager 配置' }],
    }] }
    else if (path === '/api/v1/wireguard/tunnels') body = { generation: 3, items: [] }
    else if (path === '/api/v1/network/ipv6') body = { generation: 3, ipv6: { wan: { mode: 'disabled' }, segments: [] } }
    else if (path === '/api/v1/docker/services') body = { available: false, observedAt: new Date().toISOString(), engine: {}, networks: [], containers: [], publishedPorts: [] }
    else if (path === '/api/v1/zones') body = { generation: 3, dockerAvailable: false, zones: [], forwardPolicies: [], ownership: { ownedTables: [], dockerMode: 'observe_only', prohibitedOperations: [] } }
    else if (path === '/api/v1/port-forwards') body = { generation: 3, items: [] }
    else if (path === '/api/v1/firewall/rules') body = { generation: 3, items: [{ id: 'allow-guest-dns', name: '允许访客 DNS', enabled: true, priority: 100, family: 'any', protocol: 'udp', sourceZone: 'guest', sourceCidr: '', sourcePort: 0, destinationZone: 'device', destinationCidr: '', destinationPort: 53, action: 'accept', createdAt: new Date().toISOString(), updatedAt: new Date().toISOString() }] }
    else if (path === '/api/v1/uplinks') body = { generation: 3, items: [{ id: 'primary', name: 'Primary WAN', type: 'ethernet', interfaceId: 'wan', passwordConfigured: false, usePeerDns: true, mtu: 1500, mru: 1500, enabled: true, healthTarget: '1.1.1.1' }] }
    else if (path === '/api/v1/routing/wan-groups' || path === '/api/v1/routing/policies' || path === '/api/v1/qos/policies') body = { generation: 3, items: [] }
    else if (path === '/api/v1/metrics/history') body = { resolution: 'raw', samples: [] }
    else if (path === '/api/v1/audit') body = { items: [] }
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(body) })
  })
  return requests
}

test('fresh install is routed to the trusted setup screen', async ({ page }) => {
  await mockAPI(page, false)
  await page.goto('/')
  await expect(page).toHaveURL(/\/setup$/)
  await expect(page.getByRole('heading', { name: '创建管理员账户' })).toBeVisible()
  await expect(page.getByRole('button', { name: '创建账户并登录' })).toBeEnabled()
})

test('authenticated shell exposes grouped navigation and two themes', async ({ page }) => {
  await mockAPI(page, true)
  await page.goto('/network/lan')
  await expect(page.getByRole('heading', { name: 'LAN、VLAN 与 Guest' })).toBeVisible()
  await expect(page.getByText('安全与 VPN')).toBeVisible()
  await expect(page.getByText('WireGuard', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: '深色主题' }).click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
})

test('network feature modules are real routed pages', async ({ page }) => {
  await mockAPI(page, true)
  await page.goto('/network/wan')
  await expect(page.getByRole('heading', { name: 'WAN 与 PPPoE', level: 2 })).toBeVisible()
  await page.goto('/network/qos')
  await expect(page.getByRole('heading', { name: 'QoS / CAKE', level: 2 })).toBeVisible()
  await page.goto('/performance')
  await expect(page.getByRole('heading', { name: '实时性能' })).toBeVisible()
  await page.goto('/system/audit')
  await expect(page.getByRole('heading', { name: '审计日志', level: 2 })).toBeVisible()
})

test('route changes tolerate nullable interface data and reuse WAN state', async ({ page }) => {
  const pageErrors: string[] = []
  page.on('pageerror', (error) => pageErrors.push(error.message))
  const requests = await mockAPI(page, true)

  await page.goto('/interfaces')
  await expect(page.getByRole('heading', { name: '可纳管接口' })).toBeVisible()
  await page.getByText('IPv6 PD / RA', { exact: true }).click()
  await expect(page.getByText('WAN IPv6', { exact: true })).toBeVisible()
  await page.getByText('WAN / PPPoE', { exact: true }).click()
  await expect(page.getByRole('heading', { name: 'WAN 与 PPPoE', level: 2 })).toBeVisible()
  await page.getByText('Multi-WAN / 策略路由', { exact: true }).click()
  await expect(page.getByRole('heading', { name: 'WAN 组' })).toBeVisible()
  await page.getByText('QoS / CAKE', { exact: true }).click()
  await expect(page.getByRole('heading', { name: 'QoS / CAKE', level: 2 })).toBeVisible()

  expect(requests.get('/api/v1/uplinks')).toBe(1)
  expect(requests.get('/api/v1/routing/wan-groups')).toBe(1)
  expect(requests.get('/api/v1/routing/policies')).toBe(1)
  expect(requests.get('/api/v1/qos/policies')).toBe(1)
  expect(pageErrors).toEqual([])
})

test('add interface opens a complete dialog inside the viewport', async ({ page }) => {
  await mockAPI(page, true)
  await page.goto('/interfaces')

  await page.getByRole('button', { name: '添加接口' }).first().click()
  const dialog = page.getByRole('dialog', { name: '添加接口' })
  await expect(dialog).toBeVisible()
  await expect(dialog.getByRole('heading', { name: '添加接口', exact: true })).toBeVisible()

  const box = await dialog.boundingBox()
  const viewport = page.viewportSize()
  expect(box).not.toBeNull()
  expect(viewport).not.toBeNull()
  expect(box!.y).toBeGreaterThanOrEqual(0)
  expect(box!.y + box!.height).toBeLessThanOrEqual(viewport!.height)

  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
})

test('existing bridge can be reviewed before generating an adoption draft', async ({ page }) => {
  await mockAPI(page, true)
  await page.goto('/network/lan')

  await expect(page.getByRole('heading', { name: '现有网桥' })).toBeVisible()
  await expect(page.getByText('br-office', { exact: true }).first()).toBeVisible()
  await page.getByRole('button', { name: '导入配置' }).click()
  const dialog = page.getByRole('dialog', { name: '导入 br-office' })
  await expect(dialog).toBeVisible()
  await expect(dialog.getByLabel('LAN IPv4/CIDR')).toHaveValue('192.168.50.1/24')
  await expect(dialog.getByText(/导入端口：enp3s0/)).toBeVisible()
})

test('firewall separates traffic rules, port forwards and Zone overview', async ({ page }) => {
  await mockAPI(page, true)
  await page.setViewportSize({ width: 375, height: 812 })
  await page.goto('/firewall')

  await expect(page.getByRole('heading', { name: '通信规则', level: 2 })).toBeVisible()
  await expect(page.getByText('允许访客 DNS')).toBeVisible()
  await expect(page.getByLabel('目标区域')).toHaveValue('device')
  const overflow = await page.getByRole('region', { name: '通信规则列表' }).evaluate((element) => ({ client: element.clientWidth, scroll: element.scrollWidth, body: document.body.scrollWidth, viewport: window.innerWidth }))
  expect(overflow.scroll).toBeGreaterThan(overflow.client)
  expect(overflow.body).toBeLessThanOrEqual(overflow.viewport)
  await page.getByRole('tab', { name: '端口转发' }).click()
  await expect(page.getByRole('heading', { name: '端口转发', level: 2 })).toBeVisible()
  await page.getByRole('tab', { name: '区域概览' }).click()
  await expect(page.getByText(/RouteForge 仅拥有/)).toBeVisible()
})

test('runtime pages use feature names only', async ({ page }) => {
  await mockAPI(page, true)

  await page.goto('/network/lan')
  await expect(page.getByRole('heading', { name: '网络网段' })).toBeVisible()
  await expect(page.locator('body')).not.toContainText(/\bM\d+(?:\.\d+)?\b/)
  await page.goto('/firewall')
  await expect(page.getByRole('heading', { name: '通信规则', exact: true })).toBeVisible()
  await expect(page.locator('body')).not.toContainText(/\bM\d+(?:\.\d+)?\b/)
})
