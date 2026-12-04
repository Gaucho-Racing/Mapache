export const organization = { id: 'gr', name: 'Gaucho Racing', slug: 'gaucho-racing', initials: 'GR' }

export const organizations = [organization, { id: 'sandbox', name: 'Mapache Sandbox', slug: 'sandbox', initials: 'MS' }]

export const currentUser = { name: 'Alex Rivera', initials: 'AR', title: 'Data acquisition' }

export type Role = 'Owner' | 'Admin' | 'Engineer' | 'Viewer'

export type Member = { name: string; initials: string; email: string; role: Role; subteam: string; lastActive: string }

export const members: Member[] = [
  {
    name: 'Alex Rivera',
    initials: 'AR',
    email: 'alex.rivera@gauchoracing.com',
    role: 'Owner',
    subteam: 'Data acquisition',
    lastActive: 'Now',
  },
  {
    name: 'Priya Shah',
    initials: 'PS',
    email: 'priya.shah@gauchoracing.com',
    role: 'Admin',
    subteam: 'Electrical',
    lastActive: '12 min ago',
  },
  {
    name: 'Jordan Chen',
    initials: 'JC',
    email: 'jordan.chen@gauchoracing.com',
    role: 'Engineer',
    subteam: 'Vehicle dynamics',
    lastActive: '1 hour ago',
  },
  {
    name: 'Maya Okafor',
    initials: 'MO',
    email: 'maya.okafor@gauchoracing.com',
    role: 'Engineer',
    subteam: 'Powertrain',
    lastActive: 'Yesterday',
  },
  {
    name: 'Sofia Delgado',
    initials: 'SD',
    email: 'sofia.delgado@gauchoracing.com',
    role: 'Engineer',
    subteam: 'Chassis',
    lastActive: '3 days ago',
  },
  {
    name: 'Ethan Park',
    initials: 'EP',
    email: 'ethan.park@gauchoracing.com',
    role: 'Viewer',
    subteam: 'Business',
    lastActive: '2 weeks ago',
  },
]

export const invites = [{ email: 'new.member@gauchoracing.com', role: 'Engineer' as Role, sent: '2 days ago' }]

export const serviceAccounts = [
  {
    name: 'gr26-ingest',
    id: 'ent_01JD4X8Q2M7V9K3N6B1R5T0WZC',
    description: 'On-car telemetry uplink',
    created: 'Aug 12, 2026',
    lastUsed: 'Now',
  },
  {
    name: 'grafana-readonly',
    id: 'ent_01J9ZK2W4H6P8R0T3V5X7B9D1F',
    description: 'Shop TV dashboards',
    created: 'Mar 3, 2026',
    lastUsed: '4 min ago',
  },
  {
    name: 'gr25-ingest',
    id: 'ent_01HQ7M3N5P9R1T4V6X8Z0B2D4F',
    description: 'On-car telemetry uplink',
    created: 'Sep 1, 2025',
    lastUsed: '3 days ago',
  },
]
