package racing.gaucho.mapache_mobile

import android.app.ActivityManager
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.os.BatteryManager
import android.os.Build
import android.os.Debug
import android.os.PowerManager
import android.os.Process
import android.os.StatFs
import android.os.SystemClock
import io.flutter.plugin.common.BinaryMessenger
import io.flutter.plugin.common.MethodChannel

/**
 * Samples the phone's own health for the recorder. Keys are signal names under
 * `phone.`; anything this phone does not measure is left out rather than sent
 * as zero.
 */
class PhoneHealth(private val context: Context) {
    private var cpuBaselineMs = 0L
    private var cpuBaselineAtMs = 0L

    fun register(messenger: BinaryMessenger) {
        MethodChannel(messenger, "mapache/phone_health").setMethodCallHandler { call, result ->
            when (call.method) {
                "sample" -> result.success(sample())
                else -> result.notImplemented()
            }
        }
    }

    private fun sample(): Map<String, Double> {
        val values = mutableMapOf<String, Double>()
        battery(values)
        thermal(values)
        storage(values)
        memory(values)
        cpu(values)
        return values
    }

    private fun battery(values: MutableMap<String, Double>) {
        context.registerReceiver(null, IntentFilter(Intent.ACTION_BATTERY_CHANGED))?.let { battery ->
            val level = battery.getIntExtra(BatteryManager.EXTRA_LEVEL, -1)
            val scale = battery.getIntExtra(BatteryManager.EXTRA_SCALE, -1)
            if (level >= 0 && scale > 0) values["battery.level"] = level * 100.0 / scale
            when (battery.getIntExtra(BatteryManager.EXTRA_STATUS, -1)) {
                BatteryManager.BATTERY_STATUS_DISCHARGING -> 1.0
                BatteryManager.BATTERY_STATUS_CHARGING -> 2.0
                BatteryManager.BATTERY_STATUS_FULL -> 3.0
                BatteryManager.BATTERY_STATUS_NOT_CHARGING -> 4.0
                else -> null
            }?.let { values["battery.state"] = it }
            when (battery.getIntExtra(BatteryManager.EXTRA_PLUGGED, -1)) {
                0 -> 0.0
                BatteryManager.BATTERY_PLUGGED_AC -> 1.0
                BatteryManager.BATTERY_PLUGGED_USB -> 2.0
                BatteryManager.BATTERY_PLUGGED_WIRELESS -> 3.0
                else -> null
            }?.let { values["battery.plugged"] = it }
            val tenthsCelsius = battery.getIntExtra(BatteryManager.EXTRA_TEMPERATURE, Int.MIN_VALUE)
            if (tenthsCelsius != Int.MIN_VALUE) values["battery.temperature"] = tenthsCelsius / 10.0
            val millivolts = battery.getIntExtra(BatteryManager.EXTRA_VOLTAGE, -1)
            if (millivolts > 0) values["battery.voltage"] = millivolts / 1000.0
        }

        // Positive while charging per the docs, though some vendors flip the
        // sign or report milliamps; phones without a fuel gauge report 0.
        val microamps = context.getSystemService(BatteryManager::class.java)
            ?.getIntProperty(BatteryManager.BATTERY_PROPERTY_CURRENT_NOW)
        if (microamps != null && microamps != Int.MIN_VALUE && microamps != 0) {
            values["battery.current"] = microamps / 1_000_000.0
        }

        context.getSystemService(PowerManager::class.java)?.let { power ->
            values["battery.low_power"] = if (power.isPowerSaveMode) 1.0 else 0.0
        }
    }

    /**
     * Android's seven thermal statuses folded onto iOS's four states
     * (nominal, fair, serious, critical) so one signal reads the same on both.
     * Headroom adds Android's finer forecast: 1.0 is where throttling starts.
     */
    private fun thermal(values: MutableMap<String, Double>) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) return
        val power = context.getSystemService(PowerManager::class.java) ?: return
        values["thermal.state"] = when (power.currentThermalStatus) {
            PowerManager.THERMAL_STATUS_NONE -> 0.0
            PowerManager.THERMAL_STATUS_LIGHT, PowerManager.THERMAL_STATUS_MODERATE -> 1.0
            PowerManager.THERMAL_STATUS_SEVERE -> 2.0
            else -> 3.0
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            val headroom = power.getThermalHeadroom(THERMAL_FORECAST_SECONDS)
            if (headroom.isFinite()) values["thermal.headroom"] = headroom.toDouble()
        }
    }

    private fun storage(values: MutableMap<String, Double>) {
        val stat = StatFs(context.filesDir.path)
        values["storage.free"] = stat.availableBytes.toDouble()
        values["storage.total"] = stat.totalBytes.toDouble()
    }

    private fun memory(values: MutableMap<String, Double>) {
        context.getSystemService(ActivityManager::class.java)?.let { activity ->
            val info = ActivityManager.MemoryInfo()
            activity.getMemoryInfo(info)
            values["memory.total"] = info.totalMem.toDouble()
            values["memory.available"] = info.availMem.toDouble()
            values["memory.low"] = if (info.lowMemory) 1.0 else 0.0
        }
        val app = Debug.MemoryInfo()
        Debug.getMemoryInfo(app)
        values["memory.app_used"] = app.totalPss * 1024.0
    }

    /**
     * The app's CPU time since the last sample as a percentage of one core, so
     * a busy app on several cores can pass 100. A baseline older than a minute
     * would average over time spent not recording, so it only resets.
     */
    private fun cpu(values: MutableMap<String, Double>) {
        values["cpu.cores"] = Runtime.getRuntime().availableProcessors().toDouble()
        val cpuMs = Process.getElapsedCpuTime()
        val nowMs = SystemClock.elapsedRealtime()
        val elapsedMs = nowMs - cpuBaselineAtMs
        if (cpuBaselineAtMs > 0 && elapsedMs in 1..CPU_BASELINE_MAX_AGE_MS) {
            values["cpu.app"] = (cpuMs - cpuBaselineMs) * 100.0 / elapsedMs
        }
        cpuBaselineMs = cpuMs
        cpuBaselineAtMs = nowMs
    }

    private companion object {
        const val THERMAL_FORECAST_SECONDS = 10
        const val CPU_BASELINE_MAX_AGE_MS = 60_000L
    }
}
