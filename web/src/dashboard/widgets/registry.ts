import { createRegistry } from '../widget'
import { delta } from './delta'
import { alerts, eventLog, moments } from './events'
import { friction } from './friction'
import { laps } from './laps'
import { cellTemperatures, driverCluster, energy, media, recentSessions } from './panels'
import { snapshot } from './snapshot'
import { stateTimeline } from './state-timeline'
import { traces } from './traces'
import { track } from './track'
import { values } from './values'

export const registry = createRegistry([
  traces,
  track,
  laps,
  values,
  snapshot,
  delta,
  friction,
  stateTimeline,
  moments,
  alerts,
  eventLog,
  driverCluster,
  energy,
  media,
  cellTemperatures,
  recentSessions,
])
