package racing.gaucho.mapache_mobile

import android.annotation.SuppressLint
import android.provider.Settings
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel

class MainActivity : FlutterActivity() {
    @SuppressLint("HardwareIds")
    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "racing.gaucho.mapache/identity")
            .setMethodCallHandler { call, result ->
                when (call.method) {
                    "androidId" -> result.success(Settings.Secure.getString(contentResolver, Settings.Secure.ANDROID_ID))
                    else -> result.notImplemented()
                }
            }
        PhoneHealth(applicationContext).register(flutterEngine.dartExecutor.binaryMessenger)
        BoardRelay(applicationContext).register(flutterEngine.dartExecutor.binaryMessenger)
    }
}
