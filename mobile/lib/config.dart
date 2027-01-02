class AppConfig {
  AppConfig({required this.environment, required this.apiBaseUrl, required this.mqttUri, required this.obdUri}) {
    if (mqttUri.scheme != 'mqtt' && mqttUri.scheme != 'mqtts') {
      throw ArgumentError.value(mqttUri.toString(), 'MAPACHE_MQTT_URL', 'must use mqtt:// or mqtts://');
    }
    if (mqttUri.host.isEmpty) {
      throw ArgumentError.value(mqttUri.toString(), 'MAPACHE_MQTT_URL', 'must include a host');
    }
  }

  // Defaults to staging; --dart-define-from-file=config/local.json targets a
  // local stack, which on a real phone needs the dev machine's LAN IP.
  factory AppConfig.fromEnvironment() => AppConfig(
    environment: const String.fromEnvironment('MAPACHE_ENV', defaultValue: 'staging'),
    apiBaseUrl: Uri.parse(
      const String.fromEnvironment('MAPACHE_API_URL', defaultValue: 'https://mapache-staging.racing'),
    ),
    mqttUri: Uri.parse(
      const String.fromEnvironment('MAPACHE_MQTT_URL', defaultValue: 'mqtts://mqtt.mapache-staging.racing:8883'),
    ),
    obdUri: Uri.parse(const String.fromEnvironment('MAPACHE_OBD_URL', defaultValue: 'ws://192.168.77.1:81/')),
  );

  final String environment;
  final Uri apiBaseUrl;
  final Uri mqttUri;

  /// The Apex board that reads the car, at the address it gives itself.
  final Uri obdUri;

  bool get mqttSecure => mqttUri.scheme == 'mqtts';
  String get mqttHost => mqttUri.host;
  int get mqttPort => mqttUri.hasPort ? mqttUri.port : (mqttSecure ? 8883 : 1883);
}
