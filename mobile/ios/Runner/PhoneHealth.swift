import Flutter
import UIKit
import os

/// Samples the phone's own health for the recorder. Keys are signal names
/// under `phone.`; anything iOS does not measure is left out rather than sent
/// as zero. iOS exposes no battery temperature, voltage or current.
final class PhoneHealthPlugin: NSObject {
  /// A CPU baseline older than this would average over time the app spent
  /// not recording, so the next sample only sets a new one.
  private static let cpuBaselineMaxAge: TimeInterval = 60

  private var cpuBaseline: (cpu: TimeInterval, uptime: TimeInterval)?

  static func register(with registrar: FlutterPluginRegistrar) {
    let plugin = PhoneHealthPlugin()
    FlutterMethodChannel(name: "mapache/phone_health", binaryMessenger: registrar.messenger())
      .setMethodCallHandler(plugin.handle)
  }

  private func handle(_ call: FlutterMethodCall, result: @escaping FlutterResult) {
    switch call.method {
    case "sample":
      result(sample())
    default:
      result(FlutterMethodNotImplemented)
    }
  }

  private func sample() -> [String: Double] {
    var values: [String: Double] = [:]
    let device = UIDevice.current
    let process = ProcessInfo.processInfo

    device.isBatteryMonitoringEnabled = true
    if device.batteryLevel >= 0 {
      values["battery.level"] = Double(device.batteryLevel) * 100
    }
    switch device.batteryState {
    case .unplugged: values["battery.state"] = 1
    case .charging: values["battery.state"] = 2
    case .full: values["battery.state"] = 3
    default: break
    }
    values["battery.low_power"] = process.isLowPowerModeEnabled ? 1 : 0
    values["thermal.state"] = Double(process.thermalState.rawValue)

    let keys: Set<URLResourceKey> = [.volumeAvailableCapacityForImportantUsageKey, .volumeTotalCapacityKey]
    if let volume = try? URL(fileURLWithPath: NSHomeDirectory()).resourceValues(forKeys: keys) {
      if let free = volume.volumeAvailableCapacityForImportantUsage {
        values["storage.free"] = Double(free)
      }
      if let total = volume.volumeTotalCapacity {
        values["storage.total"] = Double(total)
      }
    }

    values["memory.total"] = Double(process.physicalMemory)
    values["memory.app_available"] = Double(os_proc_available_memory())
    if let footprint = Self.footprint() {
      values["memory.app_used"] = Double(footprint)
    }

    values["cpu.cores"] = Double(process.activeProcessorCount)
    if let cpu = cpuPercent(uptime: process.systemUptime) {
      values["cpu.app"] = cpu
    }
    return values
  }

  /// The figure iOS weighs against the app's memory limit.
  private static func footprint() -> UInt64? {
    var info = task_vm_info_data_t()
    var count = mach_msg_type_number_t(MemoryLayout<task_vm_info_data_t>.size / MemoryLayout<integer_t>.size)
    let status = withUnsafeMutablePointer(to: &info) {
      $0.withMemoryRebound(to: integer_t.self, capacity: Int(count)) {
        task_info(mach_task_self_, task_flavor_t(TASK_VM_INFO), $0, &count)
      }
    }
    return status == KERN_SUCCESS ? info.phys_footprint : nil
  }

  /// The app's CPU time since the last sample as a percentage of one core,
  /// so a busy app on several cores can pass 100.
  private func cpuPercent(uptime: TimeInterval) -> Double? {
    var usage = rusage()
    guard getrusage(RUSAGE_SELF, &usage) == 0 else { return nil }
    let cpu = Self.seconds(usage.ru_utime) + Self.seconds(usage.ru_stime)
    defer { cpuBaseline = (cpu, uptime) }
    guard let last = cpuBaseline else { return nil }
    let elapsed = uptime - last.uptime
    guard elapsed > 0, elapsed <= Self.cpuBaselineMaxAge else { return nil }
    return (cpu - last.cpu) / elapsed * 100
  }

  private static func seconds(_ time: timeval) -> TimeInterval {
    TimeInterval(time.tv_sec) + TimeInterval(time.tv_usec) / 1_000_000
  }
}
