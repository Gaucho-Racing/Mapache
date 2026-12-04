import { useParams } from '@tanstack/react-router'
import { defaultVehicle, findVehicle } from '@/mocks/vehicles'

export function useVehicle() {
  const { vehicle } = useParams({ strict: false })
  return (vehicle && findVehicle(vehicle)) || defaultVehicle
}
