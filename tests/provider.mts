import { manifest } from '../packages/sdk/src/index.ts'

const base = {
  api: 1,
  publisher: 'home',
  version: '1.0.0',
  description: 'Test fixture',
  router: { minimum: '25.12.7', services: ['fw4', 'nft'] },
}
export const testService = manifest.parse({
  ...base,
  id: 'home.example',
  name: 'Example',
  dependencies: [],
  permissions: ['storage.private', 'service.manage', 'policy.protect'],
  contributes: [
    'menu.service',
    'card.service',
    'check.service',
    'device.mode',
    'device.server',
    'check.guard',
  ],
})
export const testRoutes = manifest.parse({
  ...base,
  id: 'home.rules',
  name: 'Rules',
  dependencies: [{ id: testService.id, minimum: testService.version }],
  permissions: ['storage.private', 'policy.route'],
  contributes: ['menu.routes'],
})
