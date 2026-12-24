class AppConfig {
  AppConfig({required this.environment, required this.apiBaseUrl, required this.mqttUri}) {
    if (mqttUri.scheme != 'mqtt' && mqttUri.scheme != 'mqtts') {
      throw ArgumentError.value(mqttUri.toString(), 'MAPACHE_MQTT_URL', 'must use mqtt:// or mqtts://');
    }
    if (mqttUri.host.isEmpty) {
      throw ArgumentError.value(mqttUri.toString(), 'MAPACHE_MQTT_URL', 'must include a host');
    }
  }

  // Values come from --dart-define-from-file=config/<env>.json; on a real
  // phone, local dev needs the dev machine's LAN IP instead of localhost.
  factory AppConfig.fromEnvironment() => AppConfig(
    environment: const String.fromEnvironment('MAPACHE_ENV', defaultValue: 'local'),
    apiBaseUrl: Uri.parse(const String.fromEnvironment('MAPACHE_API_URL', defaultValue: 'http://localhost:10310')),
    mqttUri: Uri.parse(const String.fromEnvironment('MAPACHE_MQTT_URL', defaultValue: 'mqtt://localhost:1883')),
  );

  final String environment;
  final Uri apiBaseUrl;
  final Uri mqttUri;

  bool get mqttSecure => mqttUri.scheme == 'mqtts';
  String get mqttHost => mqttUri.host;
  int get mqttPort => mqttUri.hasPort ? mqttUri.port : (mqttSecure ? 8883 : 1883);
}
